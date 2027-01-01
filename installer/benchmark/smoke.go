package benchmark

import (
	"context"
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

func smokeState(d snapshot, i, prev int, fsr bool) bool {
	f := d.Facts
	if d.Frame <= prev || f.Sim.Module != "end_m01aa" || f.Sim.Tick != int64(green.FirstTick+8*i) ||
		f.Sim.Source != "live" || len(f.Sim.Hash) != 64 || d.sampleSize() != defaults || len(f.Particles) != 1 {
		return false
	}
	if _, err := hex.DecodeString(f.Sim.Hash); err != nil {
		return false
	}
	if f.Sim.Faults == nil || len(f.Sim.Faults) != 0 || f.Sim.CapHits == nil || *f.Sim.CapHits != 0 ||
		f.FSR.Failures == nil || *f.FSR.Failures != 0 || string(f.FSR.Fallback) != "null" {
		return false
	}
	if fsr {
		if f.FSR.State != "ready" || !f.FSR.HoldsContext {
			return false
		}
	} else if f.FSR.State != "starting" || f.FSR.HoldsContext {
		return false
	}
	p := f.Particles[0]
	return p.Samples == 1 && p.Effects == "high" && p.Half != nil && *p.Half == 0 && p.Pixels == 1920*1080 && p.Quads > 0
}

func loadSmoke(path string) (image.RGBA64Image, error) {
	var empty image.RGBA64Image
	bad := errors.New("Не удалось проверить снимок коридора в 1920×1080.")
	const limit = 16 << 20
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() || linked(st) || st.Size() > limit {
		return empty, bad
	}
	f, err := os.Open(path)
	if err != nil {
		return empty, bad
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(st, opened) {
		return empty, bad
	}
	cfg, err := png.DecodeConfig(io.LimitReader(f, limit))
	if err != nil || cfg.Width != 1920 || cfg.Height != 1080 {
		return empty, bad
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		return empty, bad
	}
	img, err := png.Decode(io.LimitReader(f, limit))
	px, ok := img.(image.RGBA64Image)
	if err != nil || !ok || px.Bounds().Size() != image.Pt(1920, 1080) {
		return empty, bad
	}
	return px, nil
}

func readSmoke(ctx context.Context, folder string, fsr bool, progress func(int, string)) (Result, error) {
	var summary smokeSummary
	var sequence green.Sequence
	prev := 0
	for i := range green.Frames {
		if err := interrupted(ctx); err != nil {
			return Result{}, err
		}
		base := filepath.Join(folder, fmt.Sprintf("p%d", i))
		d, err := Smoke.readDump(base + ".json")
		if err != nil {
			return Result{}, err
		}
		if !smokeState(d, i, prev, fsr) {
			return Result{}, fmt.Errorf("Кадр %d из %d. KJK не подтвердил движение, полноразмерные частицы или настройки отрисовки. Повторите проверку.", i+1, green.Frames)
		}
		prev = d.Frame
		pixels, err := loadSmoke(base + ".png")
		if err != nil {
			return Result{}, err
		}
		if !sequence.Add(d.Facts.Sim.Hash, d.Elapsed, pixels) {
			return Result{}, fmt.Errorf("Кадр %d из %d. Повторился снимок или остановилась симуляция. Повторите проверку дыма.", i+1, green.Frames)
		}
		summary.add(green.Scan(pixels, nil))
		progress(67+i+1, fmt.Sprintf("Проверка цвета · %d из %d", i+1, green.Frames))
	}
	return Result{Scene: Smoke, Frames: green.Frames, smoke: summary, FSRReady: fsr}, nil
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
	lines = append(lines, "Цвета текстур и модов тоже могут попасть в подсчёт. Временные снимки удалены.")
	return strings.Join(lines, "\n")
}
