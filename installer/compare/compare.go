// Package compare captures KOTOR I portraits and landscapes using the local
// player build of KJK. It never uses the active mod profile or a saved game.
package compare

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"spirelight/discover"
	"spirelight/shading"
)

// All paths are absolute. The launcher verifies Exe before calling Run.
// Root is Spire Light's install folder. Pack selects a character pack, a
// verified catalog uniform or nothing. Settings is never modified.
type Config struct {
	Root, Exe, K1, K2, Pack              string
	Settings                             map[string]string
	Geometry, People, Portraits          bool
	Subject                              Subject
	Uniform                              Uniform
	MergeTransparency, GuardTransparency bool
	Shaders                              shading.Guards
	Edges                                discover.EdgeFilters
	Motion                               discover.Motion
}

// The detailed pass replaces the original smoothing for this comparison.
// The launcher's saved choice stays untouched.
func (cfg Config) smoothing() bool { return cfg.Geometry && !cfg.People }

const (
	module  = "end_m01aa"
	size    = "1280x720"
	settle  = "wait world; tick 375; anim 3; "
	probe   = settle + "wait 1500ms; wait 60f; dump start; quit"
	profile = `schema_version = 1
name = "Spire Light Portrait"
game = "k1"
[[layers]]
kind = "install"
name = "install"
[[layers]]
kind = "override"
name = "override"
enabled = false
[[layers]]
kind = "workshop"
name = "workshop"
enabled = false
`
	layer = `[[layers]]
kind = "mod_folder"
name = "spire_characters"
path = "assets"
enabled = true
`
)

// Classic mode's camera rig can override --camera side. Measure the actual
// position in a script-free run, then use an absolute console camera for
// both shots. KJK PARITY-FIXES.md gives head_g's height as 1.63 metres.
// Game coordinates: positive yaw from +X, negative pitch looks down.
func portraitScript(anchor state, uniform Uniform) string {
	distance, height := 1.05, 1.63
	if uniform != NoUniform {
		// Frame the full body from helmet height through both boots.
		distance, height = 3.75, 1.13
	}
	yaw := anchor.view[1] + 15
	rad := yaw * math.Pi / 180
	return settle + fmt.Sprintf("camera %.6f %.6f %.6f %.6f -4 36; wait 1500ms; wait 60f; dump start; screenshot portrait; dump end; quit",
		anchor.soles[0]+distance*math.Cos(rad), anchor.soles[1]+distance*math.Sin(rad), anchor.soles[2]+height, yaw+180)
}

// Run returns the absolute path to a standalone HTML comparison. Only
// completed comparisons are kept. Both sessions use private writable data.
func Run(ctx context.Context, cfg Config, progress func(int, string)) (path string, err error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	if progress == nil {
		progress = func(int, string) {}
	}
	defer func() {
		if err != nil && ctx.Err() != nil {
			if errors.Is(ctx.Err(), context.Canceled) {
				err = fmt.Errorf("Сравнение отменено. %w", ctx.Err())
			} else {
				err = fmt.Errorf("Время ожидания снимков истекло. %w", ctx.Err())
			}
		}
	}()
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if cfg.Uniform > FemaleUniform {
		return "", errors.New("Неизвестный вариант формы.")
	}
	player, isPlayer := cfg.Subject.playerHead()
	if !isPlayer && cfg.Subject != Trask && cfg.Subject != Carth {
		return "", errors.New("Неизвестный персонаж для сравнения.")
	}
	if cfg.Subject == Carth && (cfg.Pack == "" || cfg.Uniform != NoUniform || cfg.Geometry || cfg.People || cfg.Portraits) {
		return "", errors.New("Для сравнения Карта выберите комплект с его головой без других изменений внешности.")
	}
	if isPlayer && (cfg.Pack != "" || cfg.Uniform != NoUniform || cfg.Geometry || cfg.People || !cfg.Portraits) {
		return "", fmt.Errorf("Для сравнения %s нужны исходная модель и материалы портретов без других изменений.", player.code())
	}
	progress(0, "Проверка моделей")
	out, err := cfg.validate()
	if err != nil {
		return "", err
	}
	temp, err := os.MkdirTemp(out, ".capture-")
	if err != nil {
		return "", err
	}
	defer func() {
		if e := os.RemoveAll(temp); e != nil {
			err = errors.Join(err, fmt.Errorf("Не удалось удалить временные данные сравнения. %w", e))
		}
	}()
	calibration, before, after := filepath.Join(temp, "calibration"), filepath.Join(temp, "before"), filepath.Join(temp, "after")
	for _, work := range []string{calibration, before, after} {
		if err := os.Mkdir(work, 0700); err != nil {
			return "", err
		}
	}
	if cfg.Uniform != NoUniform && (cfg.Pack == "" || cfg.Geometry || cfg.People || cfg.Portraits) {
		return "", errors.New("Сравнивайте форму из каталога отдельно от других изменений внешности.")
	}
	pack, err := cfg.preparePack(ctx, after)
	if err != nil {
		return "", err
	}
	if !pack && !cfg.Geometry && !cfg.People && !cfg.Portraits {
		return "", errors.New("Включите «Персонажи и одежда», «Кожа, глаза и волосы» или сглаживание моделей. Также можно выбрать лицо Траска или мужскую форму Республики.")
	}
	settings, err := cfg.settings()
	if err != nil {
		return "", err
	}
	progress(10, "Эндар Спайр · настройка камеры")
	anchor, err := cfg.capture(ctx, calibration, settings, false, false, probe)
	if err != nil {
		return "", err
	}
	script := portraitScript(anchor.state, cfg.Uniform)
	progress(35, "Эндар Спайр · исходная внешность")
	left, err := cfg.capture(ctx, before, settings, false, false, script)
	if err != nil {
		return "", err
	}
	progress(65, "Эндар Спайр · модель с изменениями")
	right, err := cfg.capture(ctx, after, settings, pack, true, script)
	if err != nil {
		return "", err
	}
	progress(90, "Сверка кадров и положения персонажа")
	if anchor.state != left.state || left.state != right.state || left.lights != right.lights {
		return "", errors.New("Поза, освещение или состояние игры различаются. Повторите сравнение.")
	}
	if !pack && !right.smoothed && right.detail == (detail{}) && right.materials == (materials{}) {
		if cfg.People {
			return "", errors.New("KJK не подтвердил детализацию головы Траска или формы Республики. Проверьте версию движка и выбранные модели.")
		}
		if cfg.Portraits {
			return "", errors.New("KJK не подтвердил материалы Траска. Проверьте версию движка и выбранные текстуры.")
		}
		return "", errors.New("KJK не подтвердил сглаживание модели Траска. Добавьте лицо Траска или форму Республики.")
	}
	if bytes.Equal(left.pixels, right.pixels) {
		return "", errors.New("Кадры в области портрета совпадают. Проверьте комплект персонажей, материалы и настройки моделей.")
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if _, err = check(out, true); err != nil {
		return "", err
	}
	prefix := "Trask-"
	if cfg.Subject == Carth {
		prefix = "Carth-"
	} else if cfg.Subject == CarthHair {
		prefix = "CarthHair-"
	} else if isPlayer {
		prefix = player.code() + "-"
	} else if cfg.Uniform != NoUniform {
		prefix = cfg.Uniform.body() + "-"
	}
	folder, err := os.MkdirTemp(out, prefix+time.Now().Format("20060102-150405")+"-")
	if err != nil {
		return "", err
	}
	path = filepath.Join(folder, "index.html")
	data := cfg.page(left, right, pack)
	if err = write(path, data); err == nil {
		err = ctx.Err()
	}
	if err != nil {
		return "", errors.Join(err, os.RemoveAll(folder))
	}
	progress(100, "Сравнение готово")
	return path, nil
}

func (cfg Config) settings() ([]byte, error) {
	values := map[string]string{"display.revision": "1"}
	for k, v := range cfg.Settings {
		if strings.HasPrefix(k, "display.") {
			values[k] = v
		}
	}
	// No external lightmap cache or combat install is needed for the portrait.
	values["display.lighting"] = "enhanced"
	values["display.preset"] = "custom"
	values["display.pbr"] = "true"
	values["display.size"] = size
	values["display.mode"] = "window"
	values["display.vsync"] = "false"
	values["display.frame_gen"] = "off"
	values["display.frame_limit"] = "0"
	values["game.combat_mode"] = "kjk.kotor.classic_rtwp"
	values["game.autosave"] = "false"
	values["feedback.tutorials"] = "false"
	return json.Marshal(values)
}

func (cfg Config) environment(work string, after bool) []string {
	var env []string
	for _, pair := range os.Environ() {
		k, _, _ := strings.Cut(pair, "=")
		if strings.HasPrefix(strings.ToUpper(k), "KJK_") || strings.EqualFold(k, "RUST_LOG") {
			continue
		}
		env = append(env, pair)
	}
	models, people, portraits := "off", "off", "off"
	if after && cfg.smoothing() {
		models = "on"
	}
	if after && cfg.People {
		people = "people"
	}
	if cfg.portraitPass(after) {
		portraits = "on"
	}
	return append(cfg.Edges.Environment(cfg.Motion.Environment(env)), discover.BlendEnv(cfg.MergeTransparency), discover.GuardEnv(cfg.MergeTransparency, cfg.GuardTransparency),
		"KJK_HOME="+filepath.Join(work, "home"), "KJK_STORE="+filepath.Join(work, "store"),
		"KJK_SAVES="+filepath.Join(work, "saves"), "KJK_SETTINGS="+filepath.Join(work, "settings.json"),
		"KJK_KOTOR1="+cfg.K1, "KJK_KOTOR2="+cfg.K2, "KJK_SPIRE_MODELS="+models, "KJK_SPIRE_DETAIL="+people, "KJK_SPIRE_PORTRAITS="+portraits,
		"KJK_NO_JA=1", "KJK_MUTE=1", "KJK_MOVIES=0", "KJK_UNCAPPED=1", "KJK_NO_SPLASH=1", "RUST_LOG=info")
}

// Keep only bounded startup diagnostics, never print the log or its paths.
type startupLog struct{ data bytes.Buffer }

func (l *startupLog) Write(p []byte) (int, error) {
	l.data.Write(p[:min(len(p), (2<<20)-l.data.Len())])
	return len(p), nil
}

var vertices = regexp.MustCompile(`(?i)Spire Light n_repsold/n_traskh added vertices: face=(\d+) hair=(\d+) cloth=(\d+)\b`)

// Player heads measure only the two maps. Both shots need the same base
// material presets and lighting, including a player's opt-in mask fill.
func (cfg Config) portraitPass(after bool) bool {
	_, isPlayer := cfg.Subject.playerHead()
	return cfg.Portraits && (after || isPlayer)
}

func (cfg Config) sceneShaders(after bool) shading.Guards {
	guards := cfg.Shaders
	if !cfg.portraitPass(after) {
		guards.Face = false
		guards.Hair = false
	}
	return guards
}

// runScene always launches a fresh world and keeps all writable locations under work.
func (cfg Config) runScene(ctx context.Context, work string, settings []byte, pack, after bool, args ...string) (string, [][]byte, error) {
	if err := ctx.Err(); err != nil {
		return "", nil, err
	}
	for _, name := range []string{"home", "saves", "store"} {
		if err := os.Mkdir(filepath.Join(work, name), 0700); err != nil {
			return "", nil, err
		}
	}
	profilePath := filepath.Join(work, "profile.toml")
	contents := profile
	if pack {
		contents += layer
	}
	if err := write(profilePath, []byte(contents)); err != nil {
		return "", nil, err
	}
	if err := write(filepath.Join(work, "settings.json"), settings); err != nil {
		return "", nil, err
	}
	base := []string{"--profile", profilePath, "--lighting", "enhanced", "play"}
	cmd := exec.CommandContext(ctx, cfg.Exe, append(base, args...)...)
	cmd.Dir = work
	cmd.Env = cfg.environment(work, after)
	guards := cfg.sceneShaders(after)
	if err := guards.Attach(cmd, work, linked); err != nil {
		return "", nil, err
	}
	cmd.WaitDelay = 2 * time.Second
	var log startupLog
	cmd.Stderr, cmd.Stdout = &log, &log
	hideConsole(cmd)
	if err := cmd.Run(); err != nil {
		return "", nil, fmt.Errorf("KJK не смог сделать снимок. %w", err)
	}
	if err := ctx.Err(); err != nil {
		return "", nil, err
	}
	folder, err := runFolder(work)
	if err != nil {
		return "", nil, err
	}
	journal, err := read(filepath.Join(folder, "kjk.log"), 32<<20)
	if err != nil && !os.IsNotExist(err) {
		return "", nil, err
	}
	return folder, [][]byte{journal, log.data.Bytes()}, nil
}

func (cfg Config) capture(ctx context.Context, work string, settings []byte, pack, after bool, script string) (shot, error) {
	var result shot
	body, head := cfg.portraitModels()
	// --walk prevents the opening conversation from replacing the camera.
	// --moves fixes the controlled model's heading even without a keyboard.
	folder, logs, err := cfg.runScene(ctx, work, settings, pack, after, "--stage", module,
		"--body", body, "--head", head, "--walk", "--moves", "12s yaw 0",
		"--headless", "--size", size, "--cmds", script)
	if err != nil {
		return result, err
	}
	for _, data := range logs {
		if bytes.Contains(data, []byte("The game starts without it.")) || bytes.Contains(data, []byte("its mods are left out")) {
			return result, errors.New("KJK пропустил профиль или слой моделей. Сравнение остановлено.")
		}
		result.materials.observe(data)
		if !cfg.portraitPass(after) && result.materials != (materials{}) {
			return result, errors.New("KJK сообщил о новых материалах при выключенном режиме. Сравнение остановлено.")
		}
		result.detail.observe(data)
		if (!after || !cfg.People) && result.detail != (detail{}) {
			return result, errors.New("KJK сообщил о детализации при выключенном режиме. Сравнение остановлено.")
		}
		for _, match := range vertices.FindAllSubmatch(data, -1) {
			if !after || !cfg.smoothing() {
				return result, errors.New("KJK применил сглаживание при выключенном режиме. Сравнение остановлено.")
			}
			for _, n := range match[1:] {
				if string(n) != "0" {
					result.smoothed = true
				}
			}
		}
	}
	if player, ok := cfg.Subject.playerHead(); ok && !player.observed(logs, after) {
		return shot{}, fmt.Errorf("KJK не подтвердил материалы головы и глаз %s. Проверьте версию движка и исходные файлы K1.", player.code())
	}
	if script == probe {
		frame, err := readState(filepath.Join(folder, "start.json"), body)
		result.state = frame.state
		return result, err
	}
	if err := result.load(folder, body); err != nil {
		return shot{}, err
	}
	return result, nil
}

// Player builds use KJK_HOME/logs, checks builds use cwd/kjk-artifacts/runs.
func runFolder(work string) (string, error) {
	var found string
	for _, where := range []string{"home/logs", "kjk-artifacts/runs"} {
		dir := filepath.Join(work, where)
		if _, err := check(dir, true); os.IsNotExist(err) {
			continue
		} else if err != nil {
			return "", err
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return "", err
		}
		for _, e := range entries {
			path := filepath.Join(dir, e.Name())
			if _, err := check(path, true); err != nil {
				return "", err
			}
			if found != "" {
				return "", errors.New("KJK создал несколько папок снимков.")
			}
			found = path
		}
	}
	if found == "" {
		return "", errors.New("KJK не оставил снимок. Проверьте установку движка.")
	}
	return found, nil
}
