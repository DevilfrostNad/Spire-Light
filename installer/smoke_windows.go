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
			alert(h.hwnd, r.String(), 0x40)
		}, nil
	})
}
