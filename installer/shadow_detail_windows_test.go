package main

import (
	"encoding/json"
	"maps"
	"testing"
)

func TestShadowDetailOptIn(t *testing.T) {
	s := session{base: installation{Enhanced: true}, shadowSupport: true,
		settings: map[string]string{"display.lighting": "enhanced", "display.msaa": "taa"}}
	raw, err := json.Marshal(s.p)
	testOK(t, err)
	var old map[string]any
	testOK(t, json.Unmarshal(raw, &old))
	if _, ok := old["ShadowDetail"]; ok || s.shaders().ShadowDetail {
		t.Fatal("default profile changed")
	}
	s.p.ShadowDetail = true
	s.p.SoftFlashes = true
	s.guardSupport = true
	for _, light := range []string{"enhanced", "baked", "original", ""} {
		for _, tone := range []string{"", "agx", "agx_punchy", "aces", "rolloff", "off", "unknown"} {
			s.settings["display.lighting"] = light
			if tone == "" {
				delete(s.settings, "display.tonemap")
			} else {
				s.settings["display.tonemap"] = tone
			}
			saved := maps.Clone(s.settings)
			want := (light == "enhanced" || light == "baked") && (tone == "" || tone == "agx")
			label, hint := s.shadowLabel()
			if (label == "Вкл.") != want || hint == "" || s.shaders().ShadowDetail != want || s.smokeSession().shaders().ShadowDetail != want {
				t.Fatal(light, tone, label, hint, s.shaders())
			}
			if !s.p.ShadowDetail || !maps.Equal(saved, s.settings) || s.shaders().Flashes != s.enhancedLight() {
				t.Fatal("unrelated preferences changed")
			}
		}
	}
	s.settings["display.lighting"] = "enhanced"
	s.resetColour()
	if !s.shaders().ShadowDetail {
		t.Fatal("not restored on return to AgX")
	}
	raw, err = json.Marshal(s.p)
	testOK(t, err)
	var round preferences
	testOK(t, json.Unmarshal(raw, &round))
	if !round.ShadowDetail {
		t.Fatal("switch not saved")
	}
	for _, pair := range [][2]bool{{false, true}, {true, false}} {
		s.shadowSupport, s.base.Enhanced = pair[0], pair[1]
		label, _ := s.shadowLabel()
		if label != "Недоступно" || s.shaders().ShadowDetail {
			t.Fatal("incompatible installation")
		}
	}
}
