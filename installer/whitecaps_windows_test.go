package main

import (
	"encoding/json"
	"spirelight/benchmark"
	"strings"
	"testing"
)

func TestOceanWhitecaps(t *testing.T) {
	s := session{settings: map[string]string{"display.lighting": "enhanced", "display.msaa": "taa", "display.water": "enhanced"}}
	s.base.Enhanced, s.edgeSupport = true, true
	if s.shaders().Whitecaps {
		t.Fatal("default changed")
	}
	s.p.Whitecaps = true
	for _, c := range []struct {
		aa   string
		want bool
	}{{"taa", true}, {"fsr_quality", true}, {"1", true}, {"2", false}, {"4", false}, {"unknown", false}} {
		s.settings["display.msaa"] = c.aa
		for _, guard := range []bool{false, true} {
			s.p.WaterGuard = guard
			on := s.shaders()
			if on.Whitecaps != c.want {
				t.Fatalf("mode %q = %v", c.aa, on)
			}
			s.p.Whitecaps = false
			off := s.shaders()
			s.p.Whitecaps = true
			on.Whitecaps = false
			if on != off {
				t.Fatal("whitecaps changed another shader")
			}
		}
	}
	s.settings["display.msaa"] = "taa"
	s.settings["display.water"] = "classic"
	if s.shaders().Whitecaps || !s.p.Whitecaps {
		t.Fatal("classic water must pause")
	}
	s.settings["display.water"] = "enhanced"
	s.settings["display.lighting"] = "classic"
	if s.shaders().Whitecaps {
		t.Fatal("classic lighting")
	}
	s.settings["display.lighting"] = "baked"
	s.resetColour()
	if !s.shaders().Whitecaps {
		t.Fatal("preference lost")
	}
	s.edgeSupport = false
	if s.shaders().Whitecaps {
		t.Fatal("unsupported player")
	}
	s.edgeSupport = true
	s.base.Enhanced = false
	if s.shaders().Whitecaps {
		t.Fatal("stock player")
	}
	raw, err := json.Marshal(s.p)
	testOK(t, err)
	s.p.Whitecaps = false
	testOK(t, json.Unmarshal(raw, &s.p))
	if !s.p.Whitecaps {
		t.Fatal("not persisted")
	}
	r := benchmark.Result{Scene: benchmark.Manaan, Whitecaps: true}
	if !strings.Contains(r.String(), "пена на гребнях") {
		t.Fatal(r.String())
	}
	r.Scene = benchmark.Taris
	if strings.Contains(r.String(), "пена на гребнях") {
		t.Fatal("land scene")
	}
}
