// Package benchmark measures a fixed KOTOR I scene with the KJK player.
// Like KJK's developer-only bench verb it uses the public play and dump
// commands. Offscreen rendering still runs the renderer and the simulation.
package benchmark

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"spirelight/discover"
	"spirelight/internal/green"
	"spirelight/shading"
)

// FramePass only enables a window for the two halves of the FSR 3.1 test.
// The zero value keeps the existing offscreen measurements unchanged.
type FramePass uint8

const (
	Offscreen FramePass = iota
	WindowBase
	WindowGenerated
)

// Config uses the launcher's verified absolute paths. Profile stays where
// it is so KJK resolves mod folders relative to the original TOML file.
// Run reads Settings without changing it.
type Config struct {
	Cache                                Cache
	Pass                                 FramePass
	AwaitPipelines                       bool
	Scene                                Scene
	Exe, Profile, K1, K2                 string
	Settings                             map[string]string
	Geometry, Portraits                  bool
	MergeTransparency, GuardTransparency bool
	Shaders                              shading.Guards
	Edges                                discover.EdgeFilters
	Motion                               discover.Motion
	Grass, Detail                        string
}

const (
	Dantooine Scene = iota
	EndarSpire
	Manaan
	Taris
	Smoke // Local colour test, no timing result.
	Cantina
)

const (
	defaults = "1920x1080"
	warmup   = 5
	measure  = 8
	timeout  = 4 * time.Minute
)

// Scene selects one of the tested cameras. The zero value keeps the
// original Dantooine benchmark for existing callers.
type Scene int

func (s Scene) Name() string {
	switch s {
	case Dantooine:
		return "Дантуин"
	case Smoke:
		return "Дым в коридоре"
	case EndarSpire:
		return "Эндар Спайр"
	case Manaan:
		return "Манаан"
	case Taris:
		return "Тарис"
	case Cantina:
		return "Кантина"
	default:
		return ""
	}
}

func (s Scene) module() string {
	if s == EndarSpire || s == Smoke {
		return "end_m01aa"
	}
	if s == Manaan {
		return "manm26aa"
	}
	if s == Taris {
		return "tar_m02ac"
	}
	if s == Cantina {
		return "tar_m02ae"
	}
	return "danm14aa"
}

func (s Scene) measuresPoses() bool { return s == Taris || s == Cantina }

// Keep simulation running through the sample. The initial conversation
// would override the corridor camera, so walk the module without scripts.
func (cfg Config) arguments(size string) []string {
	s, profile := cfg.Scene, cfg.Profile
	args := []string{"--profile", profile, "play", "--stage", s.module()}
	if s == Smoke {
		return append(args, "--walk", "--body", "pmbbl", "--head", "pmhb05", "--moves", "15s yaw 0", "--headless", "--size", size, "--cmds", green.Script())
	}
	camera := "163.2 139.3 2.4 90 -5 40"
	switch s {
	case Manaan:
		camera = "7.5 -1.5 61.3 -125 -56 55"
	case EndarSpire:
		camera = "21.35 20.25 0.08 13 -4 38"
	case Taris:
		camera = "188 101 1.65 180 -4 57"
	case Cantina:
		camera = "110 116.5 1.65 180 -5 75"
	}
	if s == EndarSpire || s.measuresPoses() {
		args = append(args, "--walk", "--body", "pmbbl", "--head", "pmhb05", "--moves", "30s yaw 0")
	}
	// wait world only ends the loading screen. Give the new camera time to
	// request its pipelines. KJK collects and resets timing counters during
	// await, so finish the wait before either the warmup or the sample.
	ready := ""
	if cfg.AwaitPipelines {
		ready = "wait 12f; await /pipelines/waiting == 0 15s; "
	}
	script := fmt.Sprintf("wait world; camera %s; %sdump ready; wait %ds; dump start; wait %ds; dump end; quit", camera, ready, warmup, measure)
	if cfg.Pass == Offscreen {
		args = append(args, "--headless")
	}
	return append(args, "--size", size, "--cmds", script)
}

// Run blocks until completion or cancellation. The optional progress
// callback (0..100, Russian text) runs on the caller's goroutine.
func Run(ctx context.Context, cfg Config, progress func(int, string)) (res Result, err error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if progress == nil {
		progress = func(int, string) {}
	}
	if err := interrupted(ctx); err != nil {
		return res, err
	}
	if cfg.Scene == Smoke {
		progress(0, "Подготовка проверки дыма")
	} else {
		progress(0, "Подготовка теста FPS")
	}
	settings, err := cfg.settings()
	if err != nil {
		return res, err
	}
	work, err := os.MkdirTemp("", "Spire-Bench-")
	if err != nil {
		return res, fmt.Errorf("Не удалось создать временную папку для теста. %w", err)
	}
	defer func() {
		if e := os.RemoveAll(work); e != nil {
			err = errors.Join(err, fmt.Errorf("Не удалось удалить временную папку теста. %w", e))
		}
	}()
	folders := []string{"home", "saves"}
	if cfg.Cache.dir == "" {
		folders = append(folders, "store")
	} else if !plainDir(cfg.Cache.dir) {
		return res, errors.New("Кэш сравнения недоступен.")
	}
	for _, name := range folders {
		if err := os.Mkdir(filepath.Join(work, name), 0700); err != nil {
			return res, err
		}
	}
	data, err := json.Marshal(settings)
	if err != nil {
		return res, err
	}
	if err = os.WriteFile(filepath.Join(work, "settings.json"), data, 0600); err != nil {
		return res, err
	}
	size := settings["display.size"]
	cmd := exec.CommandContext(ctx, cfg.Exe, cfg.arguments(size)...)
	cmd.Dir = work
	cmd.Env = cfg.environment(work)
	if err = cfg.Shaders.Attach(cmd, work, linked); err != nil {
		return res, err
	}
	cmd.WaitDelay = 2 * time.Second
	hideConsole(cmd)
	progress(10, cfg.Scene.Name()+" · Загрузка · "+size)
	err = execute(cmd, progress, cfg.Scene)
	if stopped := interrupted(ctx); stopped != nil {
		return res, stopped
	}
	if err != nil {
		return res, fmt.Errorf("Не удалось запустить тест или KJK аварийно завершился. Проверьте профиль и драйвер видеокарты. %w", err)
	}
	if cfg.Scene != Smoke {
		progress(95, "Проверка данных KJK")
	}
	folder, err := runFolder(work)
	if err != nil {
		return res, err
	}
	if cfg.Scene == Smoke {
		res, err = readSmoke(ctx, folder, settings["display.msaa"] == "fsr_quality", progress)
	} else {
		res, err = cfg.Scene.readMeasurement(folder, cfg.Pass, settings["display.msaa"])
	}
	if err != nil {
		return Result{}, err
	}
	if err := interrupted(ctx); err != nil {
		return Result{}, err
	}
	if cfg.Pass != Offscreen && res.Generation.Size != size {
		return Result{}, fmt.Errorf("Окно игры имеет размер %s вместо %s. Выберите меньшее разрешение.", res.Generation.Size, size)
	}
	res.Size = size
	res.ReflectionsRequested = settings["display.rt_reflections"] == "true"
	res.ReflectionSample = cfg.Scene == Manaan && res.measuredSize == size && settings["display.msaa"] == "taa" && settings["display.frame_gen"] == "off"
	res.MergeTransparency = cfg.MergeTransparency
	res.GuardTransparency = cfg.GuardTransparency && !cfg.MergeTransparency
	if res.GuardTransparency {
		var shaderDir string
		if cfg.Shaders.Layers {
			for _, entry := range cmd.Environ() {
				if path, ok := strings.CutPrefix(entry, "KJK_SHADER_DIR="); ok {
					shaderDir = path
				}
			}
		}
		res.GuardObserved = (!cfg.Shaders.Layers || shaderDir != "") && guardObserved(folder, shaderDir)
	}
	res.EdgeFilters = cfg.Edges.Description()
	res.Motion = cfg.Motion.Description()
	res.LightmapGuard = cfg.Shaders.Lightmap
	res.RoomGuard = cfg.Shaders.Room
	res.RoomContrast = cfg.Shaders.Room && cfg.Shaders.Contrast
	res.RoomMidtones = res.RoomContrast && cfg.Shaders.Midtones
	res.SoftFlashes = cfg.Shaders.Flashes
	res.ShadowDetail = cfg.Shaders.ShadowDetail
	res.MetalFill = cfg.Shaders.Metal
	res.FaceFill = cfg.Shaders.Face && cfg.Portraits
	res.HairFill = cfg.Shaders.Hair && cfg.Portraits
	res.WaterGuard = cfg.Shaders.Water
	res.Whitecaps = cfg.Shaders.Whitecaps
	res.RaysRequested = settings["display.shadows"] == "ultra"
	res.RayOptions = rayOptions(settings)
	res.FSRRequested = strings.HasPrefix(strings.TrimSpace(settings["display.msaa"]), "fsr_")
	res.BakedFallback = cfg.Settings["display.lighting"] == "baked"
	progress(100, "Завершение проверки…")
	return res, nil
}

func interrupted(ctx context.Context) error {
	switch ctx.Err() {
	case context.DeadlineExceeded:
		return fmt.Errorf("Время ожидания теста истекло. %w", ctx.Err())
	case context.Canceled:
		return fmt.Errorf("Тест отменён. %w", ctx.Err())
	}
	return nil
}

func (c Config) settings() (map[string]string, error) {
	if c.Scene.Name() == "" {
		return nil, errors.New("Неизвестная сцена теста.")
	}
	for _, item := range []struct {
		name, path string
		dir        bool
	}{
		{"KJK", c.Exe, false}, {"профиль KJK", c.Profile, false}, {"KOTOR I", c.K1, true}, {"KOTOR II", c.K2, true},
	} {
		if !filepath.IsAbs(item.path) {
			return nil, fmt.Errorf("Укажите полный путь к %s.", item.name)
		}
		st, err := os.Stat(item.path)
		if err != nil || item.dir != st.IsDir() || (!item.dir && !st.Mode().IsRegular()) {
			return nil, fmt.Errorf("Путь к %s недоступен. Проверьте установку.", item.name)
		}
	}
	switch c.Grass {
	case "", "off", "lite", "full":
	default:
		return nil, errors.New("Неизвестный режим травы.")
	}
	if c.Detail != "" && c.Detail != "off" {
		seen := map[string]bool{}
		// Dev.16 adds a single trailing modifier to ordinary groups.
		// Legacy people modes already select their own protection.
		groups, stockOnly := strings.CutSuffix(c.Detail, ",stock-only")
		for _, group := range strings.Split(groups, ",") {
			if !stockOnly && peopleGroup(group) {
				group = "people"
			}
			switch group {
			case "people", "armor", "weapons", "droids":
				if seen[group] {
					return nil, errors.New("Группа детализации моделей указана дважды.")
				}
				seen[group] = true
			default:
				return nil, errors.New("Неизвестная группа детализации моделей.")
			}
		}
	}
	// Leave saves, profile selection, other games and recent files out.
	opts := map[string]string{"display.revision": "1", "display.lighting": "enhanced"}
	for k, v := range c.Settings {
		if strings.HasPrefix(k, "display.") || k == "game.combat_mode" || k == "game.saber_rules" || k == "install.ja" {
			opts[k] = v
		}
	}
	if opts["display.size"] == "" {
		opts["display.size"] = defaults
	}
	x, y, ok := strings.Cut(strings.ToLower(opts["display.size"]), "x")
	w, e1 := strconv.Atoi(strings.TrimSpace(x))
	h, e2 := strconv.Atoi(strings.TrimSpace(y))
	if !ok || e1 != nil || e2 != nil || w < 16 || h < 16 || w > 8192 || h > 8192 {
		return nil, errors.New("Неверное разрешение теста. Выберите разрешение в настройках графики.")
	}
	opts["display.size"] = fmt.Sprintf("%dx%d", w, h)
	// The isolated store has no downloaded lightmaps.
	if opts["display.lighting"] == "baked" {
		opts["display.lighting"] = "enhanced"
	}
	opts["display.mode"] = "window"
	opts["display.frame_limit"] = "0"
	opts["display.vsync"] = "false"
	opts["display.frame_gen"] = "off"
	if c.Pass != Offscreen {
		if c.Scene != EndarSpire || (c.Pass != WindowBase && c.Pass != WindowGenerated) {
			return nil, errors.New("Для сравнения генерации нужна сцена «Эндар Спайр».")
		}
		if !generationAA(opts["display.msaa"]) {
			return nil, errors.New("Для сравнения генерации выберите TAA или FSR.")
		}
		if c.Pass == WindowGenerated {
			opts["display.frame_gen"] = "fsr3"
		}
	}
	opts["game.autosave"] = "false"
	opts["feedback.tutorials"] = "false"
	if c.Scene == Smoke {
		if opts["display.size"] != defaults || opts["display.effects"] != "high" || opts["display.lighting"] != "enhanced" || (opts["display.msaa"] != "taa" && opts["display.msaa"] != "fsr_quality") {
			return nil, errors.New("Для теста дыма нужны 1080p, высокие эффекты, улучшенное освещение и TAA или FSR «Качество».")
		}
	}
	return opts, nil
}

func (c Config) environment(work string) []string {
	var env []string
	for _, v := range os.Environ() {
		k, _, _ := strings.Cut(v, "=")
		if !strings.HasPrefix(strings.ToUpper(k), "KJK_") && !strings.EqualFold(k, "RUST_LOG") {
			env = append(env, v)
		}
	}
	store := c.Cache.dir
	if store == "" {
		store = filepath.Join(work, "store")
	}
	geometry, grass, detail := "off", c.Grass, c.Detail
	if detail == "" {
		detail = "off"
	}
	// Match normal play: people replaces the basic smoothing pass.
	groups := strings.Split(detail, ",")
	if c.Geometry && !slices.ContainsFunc(groups, peopleGroup) {
		geometry = "on"
	}
	materials := "off"
	if c.Portraits {
		materials = "on"
	}
	if grass == "" {
		grass = "full"
	}
	if ja := c.Settings["install.ja"]; ja != "" {
		env = append(env, "KJK_JA="+ja)
	}
	return append(c.Edges.Environment(c.Motion.Environment(env)), discover.BlendEnv(c.MergeTransparency), discover.GuardEnv(c.MergeTransparency, c.GuardTransparency),
		"KJK_HOME="+filepath.Join(work, "home"), "KJK_STORE="+store,
		"KJK_SAVES="+filepath.Join(work, "saves"), "KJK_SETTINGS="+filepath.Join(work, "settings.json"),
		"KJK_KOTOR1="+c.K1, "KJK_KOTOR2="+c.K2, "KJK_SPIRE_MODELS="+geometry, "KJK_SPIRE_DETAIL="+detail,
		"KJK_SPIRE_GRASS="+grass, "KJK_SPIRE_PORTRAITS="+materials,
		"KJK_MUTE=1", "KJK_MOVIES=0", "KJK_UNCAPPED=1", "KJK_NO_SPLASH=1", "RUST_LOG=info")
}

// Each people mode owns the same switch and supersedes basic smoothing.
func peopleGroup(group string) bool {
	return group == "people" || group == "people-stock-heads" || group == "people-stock-only"
}

// Only report milestones actually observed in this run. Don't parse
// untrusted paths from engine logs or retain a copy of the console output.
func execute(cmd *exec.Cmd, progress func(int, string), scene Scene) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	ticker := time.NewTicker(300 * time.Millisecond)
	defer ticker.Stop()
	warmed := false
	seen := 0
	for {
		select {
		case err := <-done:
			return err
		case <-ticker.C:
			folder, err := runFolder(cmd.Dir)
			if err != nil {
				continue
			}
			if scene == Smoke {
				before := seen
				for seen < green.Frames {
					if _, err := os.Lstat(filepath.Join(folder, fmt.Sprintf("p%d.png", seen))); err != nil {
						break
					}
					seen++
				}
				if seen != before {
					progress(10+seen*57/green.Frames, fmt.Sprintf("Дым в коридоре · съёмка %d из %d", seen, green.Frames))
				}
				continue
			}
			if !warmed {
				if _, err := os.Lstat(filepath.Join(folder, "ready.json")); err == nil {
					warmed = true
					progress(35, fmt.Sprintf("Прогрев сцены · %d с", warmup))
				}
			}
			if _, err := os.Lstat(filepath.Join(folder, "start.json")); err == nil {
				progress(60, fmt.Sprintf("Замер FPS · %d с", measure))
				return <-done
			}
		}
	}
}
