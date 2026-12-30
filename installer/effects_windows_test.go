package main

import (
	"maps"
	"testing"

	"spirelight/discover"
)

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
