package main

import (
	"maps"
	"testing"

	"spirelight/discover"
)

func TestRoomLightIsOptional(t *testing.T) {
	for _, initial := range []string{"", "0", "0.0", "0.00", "0.35", "0.70", "1.45"} {
		s := session{settings: discover.Settings("high")}
		s.settings["display.lighting"] = "baked"
		s.settings["display.exposure_bias"] = "-0.4"
		s.settings["display.gamma"] = "0.50"
		if initial != "" {
			s.settings[roomFill.key] = initial
		}
		orig := maps.Clone(s.settings)
		_ = roomFill.label(s.roomValue())
		if !maps.Equal(orig, s.settings) {
			t.Fatal("display changed saved values")
		}
		want := map[string]string{"0.35": "0.70", "0.70": "0.00", "1.45": "0.00"}[initial]
		if want == "" {
			want = "0.35"
		}
		orig[roomFill.key] = want
		s.cycleRoomLight()
		if !maps.Equal(orig, s.settings) {
			t.Fatal(initial, s.settings)
		}
		for range 3 {
			s.cycleRoomLight()
		}
		if !maps.Equal(orig, s.settings) {
			t.Fatal("not reversible", initial)
		}
	}
}

func TestParticleWorkaroundIsReversible(t *testing.T) {
	s := session{settings: discover.Settings("high")}
	s.p.Preset = "high"
	s.p.Detail = modelDetail{People: true, Armor: true, Weapons: true, Droids: true}
	s.settings["game.combat_mode"] = "ja"
	s.settings["display.lighting"] = "baked"
	s.settings["mods.profile.k1"] = "custom"
	orig := maps.Clone(s.settings)
	for _, row := range effectRows {
		if len(row.labels) != len(row.values) || len(row.values) < 2 {
			t.Fatal(row.key)
		}
		for i, v := range row.values {
			if row.label(v) != row.labels[i] || row.next(v) != row.values[(i+1)%len(row.values)] {
				t.Fatal(row.key, v)
			}
		}
		if row.key != "display.effects" {
			continue
		}
		s.cycleGraphic(row)
		low := maps.Clone(orig)
		low["display.effects"] = "low"
		if !maps.Equal(low, s.settings) || s.p.Preset != "high" || s.p.Detail.flag() != "people,armor,weapons,droids" {
			t.Fatalf("unexpected collateral change: %+v", s)
		}
		s.cycleGraphic(row)
		if !maps.Equal(orig, s.settings) {
			t.Fatal("did not restore original settings")
		}
		return
	}
	t.Fatal("missing effects control")
}
