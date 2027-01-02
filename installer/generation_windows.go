package main

import (
	"context"
	"errors"
	"fmt"
	"spirelight/benchmark"
)

// Keep the optional foreground test separate from the offscreen preset picker.
// The two player processes have their own settings and saves. Only the imported
// assets are shared, for the lifetime of this comparison.
func (s session) compareFrames(ctx context.Context, target int, progress func(int, string)) (string, error) {
	if selectedScale(s.settings["display.msaa"]) == "" {
		return "", errors.New("Для сравнения генерации выберите TAA или FSR.")
	}
	var results [2]benchmark.Result
	err := benchmark.WithCache(func(cache benchmark.Cache) error {
		for i, pass := range []benchmark.FramePass{benchmark.WindowBase, benchmark.WindowGenerated} {
			if err := ctx.Err(); err != nil {
				return err
			}
			label := []string{"1/2 · Без генерации", "2/2 · С генерацией"}[i]
			res, err := s.measurePass(ctx, benchmark.EndarSpire, func(p int, status string) {
				if progress != nil {
					progress(50*i+p/2, label+" · "+status)
				}
			}, cache, pass)
			if err != nil {
				return fmt.Errorf("%s. %w", label, err)
			}
			if _, err := res.MeetsFPS(target); err != nil {
				return fmt.Errorf("%s. %w", label, err)
			}
			results[i] = res
		}
		return ctx.Err()
	})
	if err != nil {
		return "", err
	}
	return benchmark.GenerationReport(results[0], results[1], target)
}

func (h *hub) compareGeneration() {
	if selectedScale(h.s.settings["display.msaa"]) == "" {
		h.message("Для сравнения выберите TAA или FSR")
		return
	}
	target := h.benchFPS
	if !alert(h.hwnd, fmt.Sprintf("Сравнить генерацию кадров на «Эндар Спайр»?\n\nИгра откроется дважды. До конца замера оставьте окно игры активным. В обоих запусках лимит FPS и VSync отключены. Цель базовой частоты — %d FPS. Её можно выбрать в разделе «Тест FPS».\n\nПрофиль и сохранения останутся прежними.", target), 0x124) {
		return
	}
	h.work("Сравниваем генерацию кадров…", true, func(ctx context.Context, s session, progress func(int, string)) (func(), error) {
		report, err := s.compareFrames(ctx, target, progress)
		if err != nil {
			return nil, err
		}
		return func() {
			h.message("Сравнение завершено. Настройки не изменились")
			alert(h.hwnd, report, 0x40)
		}, nil
	})
}
