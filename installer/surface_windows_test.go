package main

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"spirelight/discover"
)

func TestSurfaceControls(t *testing.T) {
	if len(surfaceRows) != 2 || surfaceRows[0].key != "display.ao_strength" || surfaceRows[1].key != "display.pbr_specular" {
		t.Fatal(surfaceRows)
	}
	for _, row := range surfaceRows {
		s := session{base: installation{Enhanced: true}, settings: discover.Settings("high")}
		s.settings["display.lighting"] = "baked"
		s.settings["display.preset"] = "high"
		s.settings["game.combat_mode"] = "ja"
		before := maps.Clone(s.settings)
		if s.lightValue(row) != "1.00" || s.surfacePause(row.key) != "" || s.surfaceHint() == "" || !maps.Equal(before, s.settings) {
			t.Fatal("reading defaults changed the profile", row.key)
		}
		want := []string{"0.25", "0.50", "0.75", "1.00", "1.25", "1.50"}
		if !slices.Equal(row.values, want) || !slices.Equal(row.labels, []string{"25 %", "50 %", "75 %", "100 %", "125 %", "150 %"}) {
			t.Fatal(row)
		}
		for i, value := range want {
			s.settings[row.key] = value
			before[row.key] = want[(i+1)%len(want)]
			before["display.preset"] = "custom"
			s.cycleLight(row)
			if !maps.Equal(before, s.settings) {
				t.Fatal("unexpected change", row.key, value, s.settings)
			}
		}
	}
}

func TestSurfacePause(t *testing.T) {
	for _, tc := range []struct {
		name, light, aa, ao, pbr string
		stopAO, stopSpec         string
	}{
		{"normal", "enhanced", "taa", "medium", "true", "", ""},
		{"baked", "baked", "fsr_native", "low", "on", "", ""},
		{"game aliases", "enhanced", "fsr_quality", " TRUE ", "1", "", ""},
		{"legacy", "enhanced", "taa", "high", "true", "движок", "движок"},
		{"classic", "classic", "taa", "high", "true", "Enhanced", "Enhanced"},
		{"MSAA2", "enhanced", "2", "high", "true", "TAA", ""},
		{"MSAA4", "enhanced", "4", "medium", "true", "FSR", ""},
		{"AA off", "baked", "1", "high", "0", "TAA", "PBR"},
		{"AO off", "enhanced", "taa", "off", "true", "Затенение в углах", ""},
		{"PBR off", "enhanced", "taa", "high", "false", "", "PBR"},
		{"both off", "enhanced", "4", "off", " off ", "Затенение в углах", "PBR"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := session{base: installation{Enhanced: tc.name != "legacy"}, settings: map[string]string{
				"display.lighting": tc.light, "display.msaa": tc.aa, "display.preset": "balanced",
				"display.ambient_occlusion": tc.ao, "display.pbr": tc.pbr,
				aoStrength: "0.75", pbrSpecular: "1.25",
			}}
			before := maps.Clone(s.settings)
			hint := s.surfaceHint()
			for i, row := range surfaceRows {
				why := []string{tc.stopAO, tc.stopSpec}[i]
				got := s.surfacePause(row.key)
				if (got == "") != (why == "") || !strings.Contains(got, why) || !strings.Contains(hint, got) {
					t.Fatalf("%s pause %q hint %q", row.key, got, hint)
				}
				if why != "" {
					s.cycleLight(row)
				}
			}
			if !maps.Equal(before, s.settings) {
				t.Fatal("paused controls changed settings", s.settings)
			}
		})
	}
}

func TestSurfaceColourReset(t *testing.T) {
	for _, values := range []map[string]string{{}, {aoStrength: "0.83", pbrSpecular: "1.50"}} {
		s := session{base: installation{Enhanced: true}, settings: values}
		s.settings["display.lighting"] = "enhanced"
		s.settings["display.msaa"] = "taa"
		if s.surfacePause(aoStrength) == "" || s.surfacePause(pbrSpecular) != "" {
			t.Fatal("missing keys must default to AO off and PBR on")
		}
		before := maps.Clone(values)
		s.resetColour()
		if s.settings[aoStrength] != before[aoStrength] || s.settings[pbrSpecular] != before[pbrSpecular] {
			t.Fatal("colour reset touched surface controls", s.settings)
		}
	}
}
