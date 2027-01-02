package main

import (
	"encoding/json"
	"maps"
	"testing"
)

func TestSoftFlashesOptIn(t *testing.T) {
	s := session{base: installation{Enhanced: true}, guardSupport: true,
		settings: map[string]string{"display.lighting": "enhanced", "display.msaa": "taa"}}
	original := maps.Clone(s.settings)
	if s.softFlashes() || s.shaders().Flashes {
		t.Fatal("enabled without consent")
	}
	data, err := json.Marshal(s.p)
	testOK(t, err)
	var old map[string]any
	testOK(t, json.Unmarshal(data, &old))
	if _, exists := old["SoftFlashes"]; exists {
		t.Fatal("old profile changed")
	}
	s.p.SoftFlashes = true
	for _, protect := range []bool{false, true} {
		s.p.GuardTransparency = protect
		for _, aa := range []string{"taa", "fsr_quality", "fsr_balanced", "2", "4", "", "off"} {
			for _, light := range []string{"enhanced", "baked", "original"} {
				for _, merge := range []bool{false, true} {
					s.p.MergeTransparency = merge
					s.settings["display.msaa"] = aa
					s.settings["display.lighting"] = light
					before := maps.Clone(s.settings)
					want := !merge && aa == "taa" && light != "original"
					g := s.shaders()
					label, _ := s.flashLabel()
					if g.Flashes != want || (label == "Вкл.") != want || g.Layers != s.layerGuard() {
						t.Fatal(aa, light, merge, protect, g, label)
					}
					trial := s.smokeSession()
					if trial.shaders().Flashes != want {
						t.Fatal("benchmark changed flash eligibility", aa, light, merge)
					}
					if merge {
						trial.splitLayers()
						if trial.shaders().Flashes {
							t.Fatal("second smoke pass silently enabled flashes")
						}
					}
					if !s.p.SoftFlashes || !maps.Equal(before, s.settings) {
						t.Fatal("mutated preferences")
					}
				}
			}
		}
	}
	s.settings = original
	s.splitLayers()
	if !s.shaders().Flashes {
		t.Fatal("failed to restore")
	}
	var round preferences
	data, err = json.Marshal(s.p)
	testOK(t, err)
	testOK(t, json.Unmarshal(data, &round))
	if !round.SoftFlashes {
		t.Fatal("not saved")
	}
	for _, pair := range [][2]bool{{false, true}, {true, false}} {
		s.guardSupport, s.base.Enhanced = pair[0], pair[1]
		label, _ := s.flashLabel()
		if label != "Недоступно" || s.shaders().Flashes {
			t.Fatal("legacy engine")
		}
	}
}
