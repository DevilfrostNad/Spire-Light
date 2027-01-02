package benchmark

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
)

// Keep missing counters distinct from a measured zero. The headless tests
// also use Action and Generated, but do not require a physical window.
type generationStats struct {
	State, Action     string
	Wanted, Supported *bool
	Attached          *bool `json:"presenter_attached"`
	Failures          *int
	Reason            json.RawMessage
	Generated         *int    `json:"generated_frames"`
	Bypass            *int    `json:"bypass_frames"`
	Resets            *int    `json:"reset_frames"`
	PresentedFPS      float64 `json:"presented_fps"`
	PresentP95MS      float64 `json:"present_p95_ms"`
}

type generationDelay struct {
	Count int
	P95   float64
}

type generationAdapter struct{ Name, Driver, Backend string }

type windowFacts struct {
	Display struct {
		Mode, Present, Antialias string
		Physical                 []int
		Limit                    json.RawMessage `json:"frame_limit"`
	}
	Adapter generationAdapter `json:"render_adapter"`
	Camera  struct {
		At   []float64 `json:"camera_at"`
		View []float64
		FOV  float64
	} `json:"camera_frame"`
	External struct {
		OptiScaler *bool
		DLSSFG     *bool `json:"dlss_fg"`
		DLSSNR     *bool `json:"dlss_nr"`
	} `json:"external_upscalers"`
	Latency struct {
		Method  string
		Enabled *bool           `json:"frame_gen"`
		Off     generationDelay `json:"present_fg_off"`
		On      generationDelay `json:"present_fg_on"`
	}
	Duel  struct{ Rules string }
	RTWP  struct{ Mode json.RawMessage }
	Photo struct{ On *bool }
}

// Compare the same physical output and camera at both ends of each run.
// The UI reports logical dimensions, e.g. 853.33×480 at 150% desktop scale.
type generationWindow struct {
	adapter  generationAdapter
	at, view [3]float64
	fov      float64
	latency  string
}

// GenerationSample keeps interval counts separate from rolling statistics.
// KJK reports presentation intervals, not a count of frames seen on screen.
type GenerationSample struct {
	Enabled                                  bool
	Size, AA, Mode                           string
	Generated, Resets, Bypass, DroppedMS     int
	PresentedFPS, PresentP95MS, LatencyP95MS float64
	window                                   generationWindow
	frames                                   int
}

func generationAA(aa string) bool {
	switch aa {
	case "taa", "fsr_native", "fsr_quality", "fsr_balanced", "fsr_performance", "fsr_ultra_performance":
		return true
	}
	return false
}

func positiveReading(value float64) bool {
	return value > 0 && !math.IsInf(value, 0)
}

func checkGeneration(s snapshot, enabled bool, aa string) (GenerationSample, error) {
	f := &s.Facts
	g, d := f.FrameGen, f.Display
	var sample GenerationSample
	if g.Supported != nil && !*g.Supported {
		return sample, errors.New("Видеокарта или драйвер не поддерживают генерацию FSR 3.1.")
	}
	if g.Supported == nil || g.Failures == nil || *g.Failures != 0 || string(g.Reason) != "null" {
		return sample, errors.New("KJK не подтвердил готовность генерации кадров.")
	}
	if d.Mode != "Windowed" || len(d.Physical) != 2 || d.Physical[0] < 320 || d.Physical[1] < 240 ||
		d.Physical[0] > 8192 || d.Physical[1] > 8192 || d.Present != "AutoNoVsync" || string(d.Limit) != "null" {
		return sample, errors.New("Для теста нужно окно без VSync и лимита FPS.")
	}
	x := f.External
	if x.OptiScaler == nil || x.DLSSFG == nil || x.DLSSNR == nil {
		return sample, errors.New("Не удалось проверить внешние модули масштабирования.")
	}
	if *x.OptiScaler || *x.DLSSFG || *x.DLSSNR {
		return sample, errors.New("Внешний модуль масштабирования мешает сравнению.")
	}
	if f.Pipelines.Total <= 0 || f.Pipelines.Failed != 0 || f.Pipelines.Waiting != 0 {
		return sample, errors.New("Отрисовка ещё не готова.")
	}
	if !generationAA(aa) || d.Antialias != aa || f.FSR.Failures == nil || *f.FSR.Failures != 0 ||
		string(f.FSR.Fallback) != "null" || f.FSR.HoldsContext != (aa != "taa") ||
		(aa == "taa" && f.FSR.State != "starting") || (aa != "taa" && f.FSR.State != "ready") {
		return sample, errors.New("Не подтверждён выбранный режим TAA или FSR.")
	}
	if f.Sim.Module != EndarSpire.module() || f.Sim.Source != "live" || f.Sim.Faults == nil ||
		len(f.Sim.Faults) != 0 || f.Sim.CapHits == nil || *f.Sim.CapHits != 0 ||
		f.Photo.On == nil || *f.Photo.On || f.UI.Screens == nil || len(f.UI.Screens) != 0 {
		return sample, errors.New("Не подтверждена сцена на «Эндар Спайр» без меню.")
	}
	mode := ""
	switch {
	case f.Duel.Rules == "advanced" && string(f.RTWP.Mode) == `"kjk.kotor.classic_rtwp"`:
		mode = "classic"
	case f.Duel.Rules == "ja" && string(f.RTWP.Mode) == "null":
		mode = "ja"
	default:
		return sample, errors.New("Не удалось определить режим боя.")
	}
	c := f.Camera
	if len(c.At) != 3 || len(c.View) != 3 || !(c.FOV > 0 && c.FOV < 180) ||
		f.Adapter.Name == "" || f.Adapter.Backend == "" || f.Latency.Method == "" {
		return sample, errors.New("Не удалось проверить камеру и параметры вывода.")
	}
	if g.Wanted == nil || *g.Wanted != enabled || g.Attached == nil || *g.Attached != enabled ||
		f.Latency.Enabled == nil || *f.Latency.Enabled != enabled {
		return sample, errors.New("Режим генерации кадров не подтверждён.")
	}
	delay := f.Latency.Off
	if enabled {
		if g.State != "ready" || g.Action != "generate" || !positiveReading(g.PresentedFPS) || !positiveReading(g.PresentP95MS) {
			return sample, errors.New("Генерация не активна. Оставьте окно игры в фокусе.")
		}
		delay = f.Latency.On
	} else if g.State != "disabled" || g.Action != "disabled" || g.Generated == nil || *g.Generated != 0 {
		return sample, errors.New("В первом замере генерация должна быть выключена.")
	}
	if delay.Count < 4 || !positiveReading(delay.P95) {
		return sample, errors.New("Нет надёжных данных о задержке вывода.")
	}
	return GenerationSample{
		Enabled: enabled, AA: aa, Mode: mode, Size: fmt.Sprintf("%dx%d", d.Physical[0], d.Physical[1]),
		LatencyP95MS: delay.P95, PresentedFPS: g.PresentedFPS, PresentP95MS: g.PresentP95MS,
		window: generationWindow{f.Adapter, [3]float64(c.At), [3]float64(c.View), c.FOV, f.Latency.Method},
	}, nil
}

func measureGeneration(start, end snapshot, enabled bool, aa string) (GenerationSample, error) {
	a, err := checkGeneration(start, enabled, aa)
	if err != nil {
		return GenerationSample{}, fmt.Errorf("Начало замера. %w", err)
	}
	b, err := checkGeneration(end, enabled, aa)
	if err != nil {
		return GenerationSample{}, fmt.Errorf("Конец замера. %w", err)
	}
	if a.window != b.window || a.Size != b.Size || a.Mode != b.Mode {
		return GenerationSample{}, errors.New("Изменились камера, режим боя или параметры вывода.")
	}
	diff := func(x, y *int) int {
		if x == nil || y == nil || *x < 0 || *y < *x {
			return -1
		}
		return *y - *x
	}
	x, y := start.Facts.FrameGen, end.Facts.FrameGen
	b.frames = end.Frame - start.Frame
	b.Generated = diff(x.Generated, y.Generated)
	b.Bypass = diff(x.Bypass, y.Bypass)
	b.Resets = diff(x.Resets, y.Resets)
	b.DroppedMS = diff(start.Facts.Sim.Dropped, end.Facts.Sim.Dropped)
	if b.Bypass > 0 {
		return GenerationSample{}, errors.New("Генерация прервалась. Не переключайте окно во время теста.")
	}
	if start.Frame <= 0 || start.Facts.Sim.Tick <= 0 || end.Facts.Sim.Tick <= start.Facts.Sim.Tick || !b.validCounts() {
		return GenerationSample{}, errors.New("Не удалось сверить счётчики кадров за весь замер.")
	}
	return b, nil
}

func (s GenerationSample) validCounts() bool {
	if s.frames < 2 || s.DroppedMS < 0 || s.Resets < 0 || s.Bypass != 0 {
		return false
	}
	if !s.Enabled {
		return s.Generated == 0 && s.Resets == 0
	}
	// Presentation runs asynchronously. A dump can be one frame ahead.
	if s.Generated <= 0 || s.Generated > s.frames+1 || s.Resets > s.frames {
		return false
	}
	gap := s.frames - s.Generated - s.Resets
	return gap >= -1 && gap <= 1
}

// GenerationReport evaluates the base frames against the same budgets as
// the preset test. Generated frames do not count towards the target.
func GenerationReport(off, on Result, target int) (string, error) {
	if err := checkTargetFPS(target); err != nil {
		return "", err
	}
	a, b := off.Generation, on.Generation
	if off.Scene != EndarSpire || on.Scene != off.Scene || a.window != b.window ||
		a.Mode != b.Mode || a.AA != b.AA || a.Size != b.Size || !generationAA(a.AA) ||
		off.GuardObserved != on.GuardObserved || off.MergeTransparency != on.MergeTransparency ||
		off.GuardTransparency != on.GuardTransparency {
		return "", errors.New("Условия двух замеров различаются. Повторите тест.")
	}
	var pass [2]bool
	for i, r := range [...]Result{off, on} {
		s := r.Generation
		if s.Enabled != (i == 1) || !s.validCounts() || s.frames != r.Frames || s.Size != r.Size ||
			r.FSRRequested != (s.AA != "taa") || !positiveReading(s.LatencyP95MS) ||
			s.Enabled && (!positiveReading(s.PresentedFPS) || !positiveReading(s.PresentP95MS)) {
			return "", errors.New("Нет полной пары замеров с генерацией и без неё.")
		}
		ok, err := r.MeetsFPS(target)
		if err != nil {
			return "", fmt.Errorf("Замер %d. Не подтверждено время базовых кадров.", i+1)
		}
		pass[i] = ok
	}
	status := "не достигнута"
	switch {
	case pass[0] && pass[1]:
		status = "достигнута в обоих замерах"
	case pass[0]:
		status = "достигнута только без генерации"
	case pass[1]:
		status = "достигнута только с генерацией"
	}
	number := func(format string, values ...any) string {
		return strings.ReplaceAll(fmt.Sprintf(format, values...), ".", ",")
	}
	lines := []string{
		"Эндар Спайр · " + strings.ReplaceAll(a.Size, "x", "×") + " · Без генерации → С генерацией",
		number("Базовые FPS — %.2f → %.2f (%+.2f %%)", off.FPS, on.FPS, 100*(on.FPS/off.FPS-1)),
		number("Время кадра p95 / p99, мс — %.2f / %.2f → %.2f / %.2f", off.P95MS, off.P99MS, on.P95MS, on.P99MS),
		number("Задержка до вывода p95 к концу замера — %.2f → %.2f мс", a.LatencyP95MS, b.LatencyP95MS),
		fmt.Sprintf("Дополнительных кадров — %d. Сбросов генерации — %d.", b.Generated, b.Resets),
		number("Вывод с генерацией — %.2f FPS по последним интервалам (до 600)", b.PresentedFPS),
		fmt.Sprintf("Цель %d FPS по базовым кадрам %s.", target, status),
	}
	if a.DroppedMS > 0 || b.DroppedMS > 0 {
		lines = append(lines, fmt.Sprintf("Внимание! Пропуск симуляции — %d → %d мс.", a.DroppedMS, b.DroppedMS))
	}
	return strings.Join(lines, "\n"), nil
}
