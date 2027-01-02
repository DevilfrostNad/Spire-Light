package benchmark

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"

	"spirelight/internal/green"
)

type smokeParticles struct {
	Samples int
	Effects string
	Half    *int    `json:"half_res_particles"`
	Pixels  float64 `json:"view_pixels"`
	Quads   int
}

type smokeSummary struct{ patches, paired, peak, dots int }

func (s *smokeSummary) add(c green.Counts) {
	if c.Green > 0 {
		s.dots++
	}
	if c.Green >= 250 {
		s.patches++
	}
	if c.Paired >= 8 {
		s.paired++
	}
	s.peak = max(s.peak, c.Green)
}

func checkSmokeState(d snapshot, i, prev int, fsr bool) error {
	f := d.Facts
	if d.Frame <= prev || f.Sim.Module != "end_m01aa" || f.Sim.Source != "live" {
		return errors.New("KJK не подтвердил движение в коридоре.")
	}
	if want := int64(green.FirstTick + 8*i); f.Sim.Tick != want {
		return fmt.Errorf("Ожидался такт игры %d, получен %d.", want, f.Sim.Tick)
	}
	if _, err := hex.DecodeString(f.Sim.Hash); err != nil || len(f.Sim.Hash) != 64 {
		return errors.New("Нет корректного идентификатора состояния игры.")
	}
	if f.Sim.Faults == nil || f.Sim.CapHits == nil {
		return errors.New("В отчёте KJK нет данных о работе скриптов.")
	}
	if len(f.Sim.Faults) != 0 || *f.Sim.CapHits != 0 {
		return fmt.Errorf("Ошибок скриптов — %d, превышений лимита симуляции — %d.", len(f.Sim.Faults), *f.Sim.CapHits)
	}
	if err := d.renderIssue(); err != nil {
		return err
	}
	if d.windowSize() != defaults {
		return errors.New("Размер кадра не совпал с 1920×1080.")
	}
	if f.FSR.Failures == nil || *f.FSR.Failures != 0 || string(f.FSR.Fallback) != "null" {
		return errors.New("KJK не подтвердил работу без ошибок FSR и перехода на запасной режим.")
	}
	if fsr {
		if f.FSR.State != "ready" || !f.FSR.HoldsContext {
			return errors.New("FSR «Качество» ещё не готов.")
		}
	} else if f.FSR.State != "starting" || f.FSR.HoldsContext {
		return errors.New("Не удалось подтвердить работу TAA без FSR.")
	}
	if len(f.Particles) != 1 {
		return errors.New("Нет однозначного отчёта о частицах в коридоре.")
	}
	p := f.Particles[0]
	if p.Quads <= 0 {
		return errors.New("В кадре не зарегистрированы частицы уровня.")
	}
	if p.Samples != 1 || p.Effects != "high" || p.Half == nil || *p.Half != 0 || p.Pixels != 1920*1080 {
		return errors.New("KJK не подтвердил полное разрешение частиц на высоком качестве эффектов.")
	}
	return nil
}

func loadSmoke(path string) (image.RGBA64Image, error) {
	bad := errors.New("Не удалось проверить снимок коридора в 1920×1080.")
	const limit = 16 << 20
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() || linked(st) || st.Size() > limit {
		return nil, bad
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, bad
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(st, opened) {
		return nil, bad
	}
	cfg, err := png.DecodeConfig(io.LimitReader(f, limit))
	if err != nil || cfg.Width != 1920 || cfg.Height != 1080 {
		return nil, bad
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		return nil, bad
	}
	img, err := png.Decode(io.LimitReader(f, limit))
	px, ok := img.(image.RGBA64Image)
	if err != nil || !ok || px.Bounds().Size() != image.Pt(1920, 1080) {
		return nil, bad
	}
	return px, nil
}

func readSmoke(ctx context.Context, folder string, fsr bool, progress func(int, string)) (Result, error) {
	var summary smokeSummary
	var sequence green.Sequence
	var states [green.Frames * 64]byte
	prev := 0
	for i := range green.Frames {
		if err := interrupted(ctx); err != nil {
			return Result{}, err
		}
		base := filepath.Join(folder, fmt.Sprintf("p%d", i))
		d, err := Smoke.readDump(base + ".json")
		if err != nil {
			return Result{}, fmt.Errorf("Кадр %d из %d. %w", i+1, green.Frames, err)
		}
		if err := checkSmokeState(d, i, prev, fsr); err != nil {
			return Result{}, fmt.Errorf("Кадр %d из %d. %w Повторите проверку.", i+1, green.Frames, err)
		}
		prev = d.Frame
		pixels, err := loadSmoke(base + ".png")
		if err != nil {
			return Result{}, fmt.Errorf("Кадр %d из %d. %w", i+1, green.Frames, err)
		}
		if !sequence.Add(d.Facts.Sim.Hash, d.Elapsed, pixels) {
			return Result{}, fmt.Errorf("Кадр %d из %d. Повторился снимок или остановилась симуляция. Повторите проверку дыма.", i+1, green.Frames)
		}
		copy(states[i*64:], strings.ToLower(d.Facts.Sim.Hash))
		summary.add(green.Scan(pixels, nil))
		progress(67+i+1, fmt.Sprintf("Проверка цвета · %d из %d", i+1, green.Frames))
	}
	return Result{Scene: Smoke, Frames: green.Frames, smoke: summary, smokeTrace: sha256.Sum256(states[:]), FSRReady: fsr}, nil
}

// CanCompareSmoke offers one extra pass only for a complete merged run
// that actually crossed a review threshold. A single green dot is not enough.
func (r Result) CanCompareSmoke() bool {
	return r.Scene == Smoke && r.Frames == green.Frames && r.Size == "1920x1080" &&
		r.MergeTransparency && !r.GuardTransparency && !r.GuardObserved &&
		r.FSRRequested == r.FSRReady && r.smokeTrace != [sha256.Size]byte{} &&
		(r.smoke.patches > 0 || r.smoke.paired > 0)
}

// CompareSplit gates the save prompt on matching simulation states and
// settings. Keep the second report available when the runs cannot be paired.
func (r Result) CompareSplit(split Result) (string, bool) {
	if !r.CanCompareSmoke() || split.Scene != Smoke || split.Frames != r.Frames ||
		split.Size != r.Size || split.MergeTransparency || split.GuardTransparency || split.GuardObserved ||
		split.FSRReady != r.FSRReady || split.FSRRequested != r.FSRRequested ||
		split.smokeTrace != r.smokeTrace || split.EdgeFilters != r.EdgeFilters || split.Motion != r.Motion ||
		split.LightmapGuard != r.LightmapGuard || split.RoomGuard != r.RoomGuard || split.RoomContrast != r.RoomContrast ||
		split.RoomMidtones != r.RoomMidtones || split.WaterGuard != r.WaterGuard || split.SoftFlashes != r.SoftFlashes ||
		split.ShadowDetail != r.ShadowDetail ||
		split.FaceFill != r.FaceFill || split.HairFill != r.HairFill || split.MetalFill != r.MetalFill {
		msg := "Сравнение недоступно. Настройки или ход сцены различаются."
		if split.Scene == Smoke && split.Frames == green.Frames {
			msg += "\n\n" + split.String()
		}
		return msg, false
	}
	aa := "TAA"
	if r.FSRReady {
		aa = "FSR «Качество»"
	}
	line := func(mode string, s smokeSummary) string {
		return fmt.Sprintf("%s · крупных срабатываний %d, парных %d, максимум зелёных пикселей %d.", mode, s.patches, s.paired, s.peak)
	}
	lines := []string{
		"Дым за первой дверью · 1920×1080 · " + aa,
		"Совпали все 32 состояния игры. Считаем кадры с 250 и более зелёными пикселями и кадры с зелёными и пурпурными точками рядом.",
		line("Вместе", r.smoke), line("Раздельно", split.smoke),
	}
	clear := split.smoke.paired == 0 && split.smoke.patches == 0
	if clear {
		lines = append(lines, "В режиме «Раздельно» оба счётчика равны нулю. Проверьте также окна мостика в игре.")
	} else {
		lines = append(lines, "В обоих режимах есть срабатывания. На результат влияют и цвета текстур. Проверьте сцену в игре.")
	}
	return strings.Join(lines, "\n"), clear
}

func (r Result) smokeText() string {
	aa, mode := "TAA", "Раздельно"
	if r.FSRReady {
		aa = "FSR «Качество»"
	}
	switch {
	case r.MergeTransparency:
		mode = "Вместе"
	case r.GuardTransparency && !r.GuardObserved:
		return "Движок не подтвердил защиту прозрачных слоёв. Результат проверки дыма недоступен."
	case r.GuardTransparency:
		mode = "С защитой"
	}
	s := r.smoke
	lines := []string{"Эндар Спайр · 1920×1080 · " + aa + " · " + mode,
		"Улучшенное освещение, высокое качество эффектов. Генерация кадров выключена.",
		fmt.Sprintf("Зелёные пиксели в %d из %d кадров. Максимум за кадр — %d.", s.dots, r.Frames, s.peak),
		fmt.Sprintf("Кадров с 250 и более зелёными пикселями — %d.", s.patches),
		fmt.Sprintf("Кадров с соседними зелёными и пурпурными точками — %d.", s.paired)}
	switch {
	case s.patches == 0 && s.paired == 0:
		lines = append(lines, "Пороги в этой сцене не достигнуты. Проверьте также окна мостика в игре.")
	case r.MergeTransparency:
		lines = append(lines, "Выберите «Прозрачные слои → Раздельно» и повторите тест.")
	case !r.GuardTransparency:
		lines = append(lines, "Сравните этот участок с режимом «С защитой», если он доступен.")
	default:
		lines = append(lines, "Проверьте дым за первой дверью в игре. Если вспышки видны, попробуйте MSAA 4×.")
	}
	if r.ShadowDetail {
		lines = append(lines, "Выбраны детали теней с AgX.")
	}
	if r.SoftFlashes {
		lines = append(lines, "Выбрано смягчение ярких вспышек.")
	}
	lines = append(lines, "Цвета текстур и модов тоже могут попасть в подсчёт. Временные снимки удалены.")
	return strings.Join(lines, "\n")
}
