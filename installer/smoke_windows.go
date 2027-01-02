package main

import (
	"context"
	"maps"

	"spirelight/benchmark"
)

// Copy the display settings before deriving shader eligibility. The
// active profile may use MSAA, baked lighting or a different resolution.
func (s session) smokeSession() session {
	// A paused guard must stay paused even if the test uses TAA.
	s.p.GuardTransparency = s.layerGuard()
	s.p.SoftFlashes = s.softFlashes()
	s.p.ShadowDetail = s.shadowDetail()
	s.settings = maps.Clone(s.settings)
	if s.settings == nil {
		s.settings = map[string]string{}
	}
	aa := "taa"
	if s.settings["display.msaa"] == "fsr_quality" {
		aa = "fsr_quality"
	}
	for k, v := range map[string]string{
		"preset": "custom", "size": "1920x1080", "msaa": aa, "pbr": "true", "effects": "high",
		"lighting": "enhanced", "frame_gen": "off",
	} {
		s.settings["display."+k] = v
	}
	return s
}

func (h *hub) checkSmoke() {
	h.work("Готовим проверку дыма…", true, func(ctx context.Context, s session, progress func(int, string)) (func(), error) {
		r, err := s.smokeSession().measureScene(ctx, benchmark.Smoke, progress)
		if err != nil {
			return nil, err
		}
		return func() {
			h.message("Проверка дыма завершена")
			if !r.CanCompareSmoke() || !h.s.p.MergeTransparency {
				alert(h.hwnd, r.String(), 0x40)
				return
			}
			if alert(h.hwnd, r.String()+"\n\nПовторить проверку в режиме «Раздельно» и сравнить результаты? Настройки игры пока не изменятся.", 0x124) {
				h.compareSmoke(r)
			}
		}, nil
	})
}

func (h *hub) compareSmoke(first benchmark.Result) {
	h.work("Повторяем проверку с раздельными слоями…", true, func(ctx context.Context, s session, progress func(int, string)) (func(), error) {
		trial := s.smokeSession()
		trial.splitLayers()
		second, err := trial.measureScene(ctx, benchmark.Smoke, progress)
		if err != nil {
			return nil, err
		}
		return func() {
			h.message("Повторная проверка дыма завершена")
			text, offer := first.CompareSplit(second)
			if !offer || !h.s.p.MergeTransparency {
				alert(h.hwnd, text, 0x40)
				return
			}
			if alert(h.hwnd, text+"\n\nСохранить «Прозрачные слои → Раздельно» для игры? Остальные настройки останутся прежними.", 0x124) {
				h.change((*session).splitLayers)
				h.clearMeasurement()
			}
		}, nil
	})
}
