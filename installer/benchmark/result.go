package benchmark

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// FPS and MeanMS cover the entire window. KJK retains the last Samples
// frame times (up to 4000) for its median and 95th percentile.
type Result struct {
	Generation                               GenerationSample
	Scene                                    Scene
	FPS, MeanMS, P50MS, P95MS, Seconds       float64
	Frames, Samples                          int
	P99MS, MaxMS, ResidentMiB                float64
	Hitches                                  int
	Size                                     string
	BakedFallback                            bool
	EdgeFilters, Motion                      string
	LightmapGuard, RoomGuard, WaterGuard     bool
	Whitecaps                                bool
	RoomContrast, RoomMidtones               bool
	ReflectionSample                         bool
	ReflectionsRequested                     bool
	measuredSize                             string
	measurementIssue                         string
	MetalFill, FaceFill, HairFill            bool
	RaysRequested, RaysActive                bool
	RayOptions                               string
	MergeTransparency, GuardTransparency     bool
	GuardObserved, SoftFlashes, ShadowDetail bool
	WaterActive, WaterSSR, DepthFull         bool
	FSRRequested, FSRReady                   bool
	PoseMS, Posed                            float64
	TrackedBytes                             uint64
	smoke                                    smokeSummary
	smokeTrace                               [32]byte
}

func (r Result) String() string {
	if r.Scene == Smoke {
		return r.smokeText()
	}
	number := func(n float64, digits int) string {
		return strings.Replace(strconv.FormatFloat(n, 'f', digits, 64), ".", ",", 1)
	}
	line := fmt.Sprintf("%s · %s · %s FPS\nКадров за %s с — %d. Среднее время кадра — %s мс.\nМедиана — %s мс. 95%% кадров — до %s мс.",
		r.Scene.Name(), strings.ReplaceAll(r.Size, "x", "×"), number(r.FPS, 1), number(r.Seconds, 2), r.Frames,
		number(r.MeanMS, 2), number(r.P50MS, 2), number(r.P95MS, 2))
	if r.MaxMS > 0 {
		line += fmt.Sprintf("\n99%% кадров — до %s мс. Самый долгий кадр — %s мс. Кадров от 33,4 мс — %d.", number(r.P99MS, 2), number(r.MaxMS, 2), r.Hitches)
	}
	if r.Samples < r.Frames {
		line += fmt.Sprintf("\nСтатистика времени кадра, кроме среднего, рассчитана по последним %d кадрам.", r.Samples)
	}
	if r.MergeTransparency {
		line += "\nПрозрачные слои — вместе."
	} else if r.GuardTransparency && r.GuardObserved {
		line += "\nДвижок применил защиту раздельных прозрачных слоёв."
	} else if r.GuardTransparency {
		line += "\nПрозрачные слои — раздельно. Движок не подтвердил защиту."
	} else {
		line += "\nПрозрачные слои — раздельно."
	}
	if r.Scene.measuresPoses() {
		if r.Posed > 0 {
			line += "\nРасчёт поз — " + number(r.PoseMS, 2) + " мс на кадр. В среднем поз на кадр — " + number(r.Posed, 1) + "."
		} else {
			line += "\nДвижок не подтвердил расчёт поз персонажей за весь замер."
		}
	}
	if r.FaceFill {
		line += "\nВыбрана подсветка лиц в тени."
	}
	if r.HairFill {
		line += "\nВыбрана подсветка волос в тени."
	}
	if r.MetalFill {
		line += "\nВыбрана подсветка металла в тени."
	}
	if r.ShadowDetail {
		line += "\nВыбраны детали теней с AgX."
	}
	if r.SoftFlashes {
		line += "\nВыбрано смягчение ярких вспышек."
	}
	if r.RoomMidtones {
		line += "\nЗащита глубоких теней в режиме «Полутона»."
	} else if r.RoomContrast {
		line += "\nЗащита глубоких теней в режиме «Контраст»."
	} else if r.RoomGuard {
		line += "\nВключена защита глубоких теней при подсветке."
	}
	if r.Scene == Manaan {
		switch {
		case !r.WaterActive:
			line += "\nУлучшенная вода в движении не подтверждена на обеих границах замера."
		case r.WaterSSR:
			line += "\nУлучшенная вода и отражения SSR активны в начале и конце замера."
		default:
			line += "\nУлучшенная вода активна. Движок не подтвердил SSR на обеих границах замера."
		}
	}
	if r.Whitecaps && r.Scene == Manaan {
		line += "\nВыбрана пена на гребнях волн."
	}
	if r.WaterGuard {
		line += "\nВыбран фильтр преломления на глубине."
		if r.Scene == Manaan {
			if r.DepthFull {
				line += " Глубина рассчитана для всех кадров замера."
			} else {
				line += " Полный расчёт глубины не подтверждён."
			}
		}
	}
	if r.LightmapGuard {
		line += "\nВключена защита стыков карты освещения."
	}
	if r.Motion != "" {
		line += "\nДвижение — " + r.Motion + "."
	}
	if r.EdgeFilters != "" {
		line += "\nЗапрошены фильтры границ — " + r.EdgeFilters + "."
	}
	if r.BakedFallback {
		line += "\nВ тесте использовано улучшенное освещение без загруженных карт света."
	}
	if r.FSRRequested {
		if r.FSRReady {
			line += "\nFSR — контекст готов, ошибок нет."
		} else {
			line += "\nFSR запрошен, но KJK не подтвердил его работу без ошибок."
		}
	}
	if r.RaysActive {
		line += "\nТрассировка лучей активна в начале и конце замера."
	} else if r.RaysRequested {
		line += "\nВыбрано «Ультра». Движок не подтвердил трассировку на обеих границах замера."
	}
	if r.RaysRequested && r.RayOptions != "" {
		line += "\nВыбранные эффекты RT — " + r.RayOptions + "."
		if r.RaysActive {
			line += " Тест не проверяет каждый эффект отдельно."
		}
	}
	if r.ResidentMiB > 0 {
		line += "\nОперативная память процесса в конце теста — " + number(r.ResidentMiB, 1) + " МиБ."
	}
	if r.TrackedBytes > 0 {
		line += "\nРесурсы, учтённые KJK к концу теста — " + number(float64(r.TrackedBytes)/(1<<20), 1) + " МиБ. Это часть расхода видеопамяти."
	}
	return line
}

func plainDir(path string) bool {
	st, err := os.Lstat(path)
	return err == nil && st.IsDir() && !linked(st)
}

// Player builds use KJK_HOME/logs/<id>. Builds with KJK's checks feature
// use cwd/kjk-artifacts/runs/<id> (crates/game/src/run_files.rs).
func runFolder(work string) (string, error) {
	var found string
	for _, pair := range [][2]string{{"home", "logs"}, {"kjk-artifacts", "runs"}} {
		base := filepath.Join(work, pair[0])
		parent := filepath.Join(base, pair[1])
		if !plainDir(base) || !plainDir(parent) {
			continue
		}
		entries, err := os.ReadDir(parent)
		if err != nil {
			continue
		}
		for _, e := range entries {
			path := filepath.Join(parent, e.Name())
			if !plainDir(path) {
				continue
			}
			if found != "" {
				return "", errors.New("Найдено несколько папок с результатами теста.")
			}
			found = path
		}
	}
	if found == "" {
		return "", errors.New("KJK не создал папку с результатами теста.")
	}
	return found, nil
}

// The marker is emitted on the first guarded draw, not on option parsing.
// Missing evidence does not invalidate frame timings. Read a bounded prefix
// of this run's log, ignoring unrelated text and never exposing local paths.
// For strict layers, also require KJK to acknowledge the verified folder.
func guardObserved(folder, shaderDir string) bool {
	path := filepath.Join(folder, "kjk.log")
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() || linked(st) {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(st, opened) {
		return false
	}
	scan := bufio.NewScanner(io.LimitReader(f, 16<<20))
	scan.Buffer(make([]byte, 16<<10), 1<<20)
	const marker = "INFO game_render::legacy_blend: Spire Light layer guard active"
	const shaderMarker = "INFO kjk_game::shader_checks: KJK_SHADER_DIR: the shaders it holds are read from "
	guard, shaders := false, shaderDir == ""
	for scan.Scan() {
		_, rest, ok := strings.Cut(scan.Text(), " ")
		if !ok {
			continue
		}
		switch strings.TrimSpace(rest) {
		case marker:
			guard = true
		case shaderMarker + shaderDir:
			shaders = true
		}
		if guard && shaders {
			return true
		}
	}
	return false
}

// ray_structures measures the scene, not the contribution of each pass.
// Report only explicit settings and keep a disabled SSR prerequisite visible.
func rayOptions(s map[string]string) string {
	var names []string
	switch s["display.rt_direct"] {
	case "auto":
		names = append(names, "прямой свет (авто)")
	case "all":
		names = append(names, "прямой свет (все)")
	}
	if s["display.rt_gi"] == "true" {
		names = append(names, "непрямой свет")
	}
	if s["display.rt_reflections"] == "true" {
		label := "отражения"
		if s["display.ssr"] == "off" {
			label += " (нужно включить SSR)"
		}
		names = append(names, label)
	}
	return strings.Join(names, ", ")
}

// Require live scene structures and a tracing pass, not just device support.
// A positive result does not imply a particular GI or reflection pass ran.
type rayStats struct {
	Available, Traced bool
	Held              *bool
	Frames, Instances int
}

func (r rayStats) active() bool {
	return r.Available && r.Traced && r.Held != nil && !*r.Held && r.Frames > 0 && r.Instances > 0
}

type waterStats struct {
	Modern bool  `json:"modern_water"`
	SSR    bool  `json:"ssr_active"`
	Frozen *bool `json:"frozen"`
}

func (w waterStats) active() bool {
	return w.Modern && w.Frozen != nil && !*w.Frozen
}

type depthStats struct {
	Coverage string
	Frames   struct{ Full, None *int }
}

// Use the frame deltas as well as both endpoints. KJK can temporarily
// disable the depth prepass even when it is on at both ends.
func fullDepth(start, end depthStats, frames int) bool {
	a, b := start.Frames, end.Frames
	return start.Coverage == "full" && end.Coverage == "full" && frames > 0 &&
		a.Full != nil && b.Full != nil && *a.Full >= 0 && *b.Full >= *a.Full && *b.Full-*a.Full == frames &&
		a.None != nil && b.None != nil && *a.None >= 0 && *a.None == *b.None
}

type poseTotals struct {
	Frames *int     `json:"pose_frames"`
	Posed  *int     `json:"posed_sum"`
	MS     *float64 `json:"pose_ms_sum"`
}

// These are monotonically increasing totals since load. Use only a
// complete interval and exclude the warmup from both means.
func poseMeans(a, b poseTotals, frames int) (float64, float64) {
	if frames <= 0 || a.Frames == nil || b.Frames == nil || *a.Frames < 0 || *b.Frames < *a.Frames || *b.Frames-*a.Frames != frames ||
		a.Posed == nil || b.Posed == nil || *a.Posed < 0 || *b.Posed <= *a.Posed ||
		a.MS == nil || b.MS == nil || *a.MS < 0 || *b.MS <= *a.MS {
		return 0, 0
	}
	return (*b.MS - *a.MS) / float64(frames), float64(*b.Posed-*a.Posed) / float64(frames)
}

type snapshot struct {
	Frame   int
	Elapsed int `json:"elapsed_ms"`
	Facts   struct {
		windowFacts
		Sim struct {
			Dropped      *int `json:"dropped_ms"`
			Module       string
			Tick         int64
			Source, Hash string
			Faults       []json.RawMessage `json:"script_faults"`
			CapHits      *int              `json:"cap_hits"`
		}
		Pipelines struct{ Failed, Waiting, Total int }
		UI        struct {
			Window  []float64
			Screens []string
		}
		FrameGen   generationStats `json:"frame_gen"`
		Characters poseTotals
		Particles  []smokeParticles `json:"level_particles"`
		Water      waterStats       `json:"spire_water"`
		Depth      depthStats       `json:"depth_prepass"`
		Rays       rayStats         `json:"ray_structures"`
		FSR        struct {
			State        string
			HoldsContext bool `json:"holds_context"`
			Failures     *int
			Fallback     json.RawMessage
		}
		Ledger struct {
			Bytes uint64 `json:"total_tracked_vram_bytes"`
		} `json:"vram_ledger"`
		Vitals struct {
			Frames      int
			ResidentMiB float64 `json:"resident_mb"`
			FrameMS     struct {
				P50, P95, P99, Max float64
				Hitches            *int
			} `json:"frame_ms"`
			Views struct{ Mean float64 }
		}
	}
}

func (scene Scene) readDump(path string) (snapshot, error) {
	var s snapshot
	const limit = 64 << 20
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() || linked(st) || st.Size() > limit {
		return s, errors.New("KJK не записал корректный отчёт о кадрах.")
	}
	f, err := os.Open(path)
	if err != nil {
		return s, fmt.Errorf("Не удалось прочитать отчёт KJK. %w", err)
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(st, opened) {
		return s, errors.New("Отчёт KJK изменился во время проверки.")
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(data) > limit || json.Unmarshal(data, &s) != nil {
		return s, errors.New("Повреждён отчёт KJK о времени кадров.")
	}
	if !strings.EqualFold(s.Facts.Sim.Module, scene.module()) || s.Facts.Sim.Tick <= 0 {
		return s, fmt.Errorf("KJK не подтвердил запуск сцены «%s».", scene.Name())
	}
	if s.Facts.Pipelines.Failed != 0 || s.Facts.Vitals.Views.Mean <= 0 {
		return s, errors.New("KJK не подтвердил корректную отрисовку сцены. Проверьте драйвер видеокарты.")
	}
	return s, nil
}

func (s snapshot) renderIssue() error {
	f := s.Facts
	if f.Pipelines.Waiting > 0 {
		return fmt.Errorf("Отрисовка ещё готовится. В очереди графических конвейеров — %d.", f.Pipelines.Waiting)
	}
	if f.Pipelines.Total <= 0 || f.Pipelines.Failed != 0 || f.Pipelines.Waiting != 0 {
		return errors.New("KJK не подтвердил готовность графических конвейеров.")
	}
	if f.FrameGen.Action != "disabled" || f.FrameGen.Generated == nil || *f.FrameGen.Generated != 0 {
		return errors.New("Не удалось подтвердить, что генерация кадров отключена.")
	}
	return nil
}

func (s snapshot) windowSize() string {
	w := s.Facts.UI.Window
	if len(w) != 2 || w[0] < 16 || w[1] < 16 || w[0] > 8192 || w[1] > 8192 {
		return ""
	}
	return fmt.Sprintf("%gx%g", w[0], w[1])
}

// Comparisons need native frames at both boundaries. Keep legacy single
// runs usable and retain only a safe diagnostic after removing the dumps.
func sampleInterval(start, end snapshot) (size, issue string) {
	// Older players omit the entire set of measurement fields.
	missing := func(s *snapshot) bool {
		f := &s.Facts
		return f.UI.Window == nil && f.FrameGen.Action == "" && f.FrameGen.Generated == nil &&
			f.Pipelines.Total == 0 && f.Pipelines.Waiting == 0 && f.Pipelines.Failed == 0
	}
	if missing(&start) && missing(&end) {
		return "", ""
	}
	for i, s := range []*snapshot{&start, &end} {
		boundary := [...]string{"Начало замера", "Конец замера"}[i]
		if err := s.renderIssue(); err != nil {
			return "", boundary + ". " + err.Error()
		}
		window := s.windowSize()
		if window == "" {
			return "", boundary + ". KJK не подтвердил размер кадра."
		}
		if i == 1 && window != size {
			return "", fmt.Sprintf("Размер кадра изменился с %s в начале замера до %s в конце.", size, window)
		}
		size = window
	}
	return size, ""
}

func (scene Scene) readResult(folder string) (Result, error) {
	return scene.readMeasurement(folder, Offscreen, "")
}

func (scene Scene) readMeasurement(folder string, pass FramePass, aa string) (Result, error) {
	start, err := scene.readDump(filepath.Join(folder, "start.json"))
	if err != nil {
		return Result{}, err
	}
	end, err := scene.readDump(filepath.Join(folder, "end.json"))
	if err != nil {
		return Result{}, err
	}
	if start.Frame <= 0 || start.Elapsed < warmup*1000 || end.Frame <= start.Frame || end.Elapsed <= start.Elapsed || end.Facts.Sim.Tick <= start.Facts.Sim.Tick {
		return Result{}, errors.New("Сцена остановилась или счётчики KJK некорректны.")
	}
	frames, ms := end.Frame-start.Frame, end.Elapsed-start.Elapsed
	if frames < 2 || ms < measure*1000 || int64(ms) > timeout.Milliseconds() {
		return Result{}, errors.New("Интервал измерения KJK неполный или некорректный.")
	}
	v := end.Facts.Vitals
	if v.Frames != min(frames, 4000) || v.FrameMS.P50 <= 0 || v.FrameMS.P95 < v.FrameMS.P50 || v.FrameMS.P95 > float64(ms)+1 {
		return Result{}, errors.New("KJK не подтвердил статистику времени кадров за измеренный интервал.")
	}
	// KJK counts frames >= 33.4 ms over the same rolling window as p95.
	// Older players may omit the entire tail or just the count. Keep their
	// valid FPS result without reporting an unconfirmed zero.
	var p99, peak, resident float64
	var hitches int
	if t := v.FrameMS; t.Hitches != nil && *t.Hitches >= 0 && *t.Hitches <= v.Frames &&
		t.P99 >= t.P95 && t.Max >= t.P99 && t.Max <= float64(ms)+1 &&
		(*t.Hitches > 0) == (t.Max >= 33.4) {
		p99, peak, hitches = t.P99, t.Max, *t.Hitches
	}
	if v.ResidentMiB > 0 && v.ResidentMiB < 1<<30 {
		resident = v.ResidentMiB
	}
	fsr := end.Facts.FSR
	var poseMS, posed float64
	if scene.measuresPoses() {
		poseMS, posed = poseMeans(start.Facts.Characters, end.Facts.Characters, frames)
	}
	var generation GenerationSample
	var measured, issue string
	if pass == Offscreen {
		measured, issue = sampleInterval(start, end)
	} else {
		generation, err = measureGeneration(start, end, pass == WindowGenerated, aa)
		if err != nil {
			return Result{}, err
		}
		measured = generation.Size
	}
	water := scene == Manaan && start.Facts.Water.active() && end.Facts.Water.active()
	return Result{
		Generation:   generation,
		measuredSize: measured, measurementIssue: issue,
		P99MS: p99, MaxMS: peak, Hitches: hitches, ResidentMiB: resident,
		PoseMS: poseMS, Posed: posed,
		WaterActive:  water,
		DepthFull:    scene == Manaan && fullDepth(start.Facts.Depth, end.Facts.Depth, frames),
		WaterSSR:     water && start.Facts.Water.SSR && end.Facts.Water.SSR,
		FSRReady:     fsr.State == "ready" && fsr.HoldsContext && fsr.Failures != nil && *fsr.Failures == 0 && string(fsr.Fallback) == "null",
		TrackedBytes: end.Facts.Ledger.Bytes,
		RaysActive:   start.Facts.Rays.active() && end.Facts.Rays.active(),
		Scene:        scene, Frames: frames, Seconds: float64(ms) / 1000, FPS: 1000 * float64(frames) / float64(ms), MeanMS: float64(ms) / float64(frames),
		Samples: v.Frames, P50MS: v.FrameMS.P50, P95MS: v.FrameMS.P95,
	}, nil
}
