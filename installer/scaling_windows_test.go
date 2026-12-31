package main

import (
	"maps"
	"testing"

	"spirelight/discover"
)

func TestTextScaleIndependentAndBounded(t *testing.T) {
	s := session{settings: discover.Settings("high")}
	s.settings["display.small_fonts"] = "large"
	s.settings["display.msaa"] = "fsr_quality"
	s.settings["display.size"] = "1280x720"
	orig := maps.Clone(s.settings)
	if s.textPercent() != 100 || !maps.Equal(s.settings, orig) {
		t.Fatal("reading text scale changed defaults")
	}
	for _, v := range []string{"110", "120", "130", "140", "150", "150"} {
		s.changeText(1)
		orig[textScaleKey] = v
		if !maps.Equal(s.settings, orig) {
			t.Fatal("increase", v)
		}
	}
	for _, v := range []string{"140", "130", "120", "110", "100", "90", "80", "80"} {
		s.changeText(-1)
		orig[textScaleKey] = v
		if !maps.Equal(s.settings, orig) {
			t.Fatal("decrease", v)
		}
	}
	for _, unexpected := range []string{"", "085", "090", " 80", "110%", "99", "115", "200", "auto"} {
		s.settings[textScaleKey] = unexpected
		if s.textPercent() != 100 || s.settings[textScaleKey] != unexpected {
			t.Fatal("changed unknown setting", unexpected)
		}
		s.changeText(0)
		orig[textScaleKey] = "100"
		if !maps.Equal(s.settings, orig) {
			t.Fatal("reset changed other settings")
		}
	}
	s.changeText(1)
	s.portable60()
	if s.textPercent() != 110 {
		t.Fatal("portable mode changed text scale")
	}
}

func TestScaleModes(t *testing.T) {
	s := session{settings: discover.Settings("high")}
	for _, v := range []string{"taa", "fsr_native", "fsr_quality", "fsr_balanced", "fsr_performance", "fsr_ultra_performance"} {
		s.setScale(v)
		if selectedScale(v) == "" || s.settings["display.msaa"] != v {
			t.Fatal(v)
		}
		if !s.toggleGeneration() || s.settings["display.frame_gen"] != "fsr3" || !s.generating() {
			t.Fatal(v)
		}
		if !s.toggleGeneration() || s.settings["display.frame_gen"] != "off" {
			t.Fatal(v)
		}
	}
	s.settings["display.msaa"] = "4"
	before := maps.Clone(s.settings)
	s.setScale("dlss_quality")
	if s.toggleGeneration() || !maps.Equal(s.settings, before) {
		t.Fatal("overrode a custom MSAA mode")
	}
	s.settings["display.frame_gen"] = "fsr3"
	if !s.toggleGeneration() || s.generating() {
		t.Fatal("could not disable generation")
	}
}

func TestMSAACompatibility(t *testing.T) {
	s := session{settings: discover.Settings("high")}
	s.settings["display.shadows"] = "ultra"
	s.settings["display.msaa"] = "fsr_quality"
	s.settings["display.frame_gen"] = "fsr3"
	s.settings["display.frame_limit"] = "90"
	s.settings["display.size"] = "1920x1080"
	s.settings["game.combat_mode"] = "ja"
	want := maps.Clone(s.settings)
	for _, bad := range []string{"", "1", "8", "msaa_2", "fsr_quality"} {
		s.useMSAA(bad)
		if !maps.Equal(s.settings, want) {
			t.Fatalf("invalid MSAA selection %q changed settings", bad)
		}
	}
	want["display.frame_gen"] = "off"
	for _, samples := range []string{"2", "4", "2", "2"} {
		s.settings["display.frame_gen"] = "fsr3"
		s.useMSAA(samples)
		want["display.msaa"] = samples
		if s.toggleGeneration() || s.canEnableRays() || !maps.Equal(s.settings, want) {
			t.Fatalf("MSAA %s changed unrelated options or allowed incompatible mode: %v", samples, s.settings)
		}
	}
	s.setScale("taa")
	want["display.msaa"] = "taa"
	if !s.canEnableRays() || !maps.Equal(s.settings, want) {
		t.Fatal("did not return to native TAA with retained settings")
	}
}

func TestPortableSettings(t *testing.T) {
	s := session{settings: discover.Settings("high")}
	s.settings["display.size"] = "1920x1080"
	s.settings["display.lighting"] = "baked"
	s.settings["display.frame_gen"] = "fsr3"
	s.settings["game.combat_mode"] = "ja"
	want := maps.Clone(s.settings)
	want["display.msaa"] = "fsr_quality"
	want["display.effects"] = "low"
	want["display.frame_gen"] = "off"
	want["display.frame_limit"] = "60"
	s.portable60()
	s.portable60()
	if !maps.Equal(s.settings, want) {
		t.Fatalf("profile changed unrelated keys: %v", s.settings)
	}
}
func TestLimitCycleAndGenAlias(t *testing.T) {
	s := session{settings: discover.Settings("balanced")}
	for _, want := range []string{"30", "40", "60", "90", "120", "144", "0"} {
		s.nextLimit()
		if s.settings[frameLimit.key] != want {
			t.Fatalf("expected %s", want)
		}
	}
	s.settings["display.frame_gen"] = " FSR3 "
	if !s.generating() || !s.toggleGeneration() || s.generating() {
		t.Fatal("unrecognized generation alias")
	}
}
