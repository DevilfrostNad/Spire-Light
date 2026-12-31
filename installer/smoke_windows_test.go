package main

import (
	"maps"
	"testing"
)

func TestSmokeSession(t *testing.T) {
	for _, aa := range []string{"taa", "fsr_quality", "4", "fsr_performance"} {
		for _, lighting := range []string{"enhanced", "baked"} {
			s := session{settings: map[string]string{"display.msaa": aa, "display.size": "1280x720", "display.lighting": lighting, "display.frame_gen": "2x", "display.effects": "low", "install.ja": "qa"}}
			s.base.Enhanced = true
			s.guardSupport = true
			s.p.GuardTransparency = true
			before := maps.Clone(s.settings)
			active := s.layerGuard()
			next := s.smokeSession()
			if !maps.Equal(before, s.settings) || !s.p.GuardTransparency || active != next.layerGuard() || active != next.shaders().Layers {
				t.Fatal("changed user profile or activated paused guard")
			}
			want := "taa"
			if aa == "fsr_quality" {
				want = aa
			}
			for k, v := range map[string]string{"display.msaa": want, "display.lighting": "enhanced", "display.frame_gen": "off", "display.effects": "high", "display.size": "1920x1080", "install.ja": "qa"} {
				if next.settings[k] != v {
					t.Fatal(k, next.settings[k])
				}
			}
		}
	}
}
