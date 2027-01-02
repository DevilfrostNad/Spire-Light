package main

import (
	"encoding/json"
	"maps"
	"reflect"
	"testing"
)

func k1LightSession() session {
	return session{
		base: installation{Enhanced: true}, edgeSupport: true, guardSupport: true, stockGearSupport: true,
		p:        preferences{Preset: "lite", K1R: true, Russian: true, GuardTransparency: true, Detail: modelDetail{Armor: true}, ModelFiles: map[string]string{"unrelated": "test"}},
		settings: map[string]string{"display.size": "3440x1440", "display.msaa": "fsr_quality", "display.rt_direct": "off", "game.combat_mode": "ja", "display.tonemap": "aces"},
	}
}

func TestK1LightRestoreAfterRestart(t *testing.T) {
	for _, values := range []map[string]string{
		nil,
		{"display.lighting": "classic", "display.pbr": "false", "display.dark_room_light": "0.13", "display.preset": "balanced"},
		{"display.lighting": "baked", "display.pbr": "true", "display.dark_room_light": "0.70", "display.preset": "custom"},
		{"display.lighting": "enhanced", "display.pbr": "true", "display.dark_room_light": "0.35"},
	} {
		s := k1LightSession()
		maps.Copy(s.settings, values)
		s.p.RoomGuard = true
		s.p.HairFill = true
		s.p.Portraits = s.canUsePortraits()
		old := s.p
		orig := maps.Clone(s.settings)
		s.enableK1Light()
		b := s.p.BeforeK1Light
		s.enableK1Light()
		g := s.shaders()
		if b == nil || b != s.p.BeforeK1Light || !g.Face || !g.Hair || !g.Masked || !g.Lightmap || !g.Room || !g.Contrast || g.Water || g.Metal || !g.Layers {
			t.Fatal(g)
		}
		if orig["display.lighting"] == "baked" && (s.settings["display.lighting"] != "baked" || s.settings["display.dark_room_light"] != "0.70") {
			t.Fatal(s.settings)
		}
		for k, v := range orig {
			switch k {
			case "display.lighting", "display.pbr", "display.dark_room_light", "display.preset":
			default:
				if s.settings[k] != v {
					t.Fatal(k)
				}
			}
		}
		data, err := json.Marshal(s.p)
		s.p = preferences{}
		if err != nil || json.Unmarshal(data, &s.p) != nil {
			t.Fatal("preferences")
		}
		s.restoreK1Light()
		s.restoreK1Light()
		if !maps.Equal(s.settings, orig) || !reflect.DeepEqual(old, s.p) {
			t.Fatal(s.settings, s.p, old)
		}
	}
}

func TestK1LightKeepsPlayerChanges(t *testing.T) {
	s := k1LightSession()
	s.settings["display.lighting"] = "classic"
	s.p.HairFill = true
	s.enableK1Light()
	s.p.HairFill = false
	s.p.RoomContrast = false
	s.p.WaterGuard = true
	s.settings["display.dark_room_light"] = "0.70"
	s.settings["display.lighting"] = "baked"
	s.settings["display.preset"] = "high"
	s.settings["game.combat_mode"] = classic
	s.restoreK1Light()
	if s.p.HairFill || !s.p.RoomGuard || s.p.RoomContrast || !s.p.WaterGuard || s.settings["display.dark_room_light"] != "0.70" || s.settings["display.lighting"] != "baked" || s.settings["display.preset"] != "high" || s.settings["game.combat_mode"] != classic {
		t.Fatal(s.p, s.settings)
	}
}
func TestMidtonesAndK1LightRestore(t *testing.T) {
	for _, before := range []bool{false, true} {
		s := k1LightSession()
		s.settings["display.lighting"] = "enhanced"
		s.settings["display.dark_room_light"] = "0.70"
		s.p.RoomGuard, s.p.RoomContrast, s.p.RoomMidtones = before, before, before
		s.enableK1Light()
		if !s.shaders().Contrast || s.shaders().Midtones {
			t.Fatal(s.shaders())
		}
		if !before {
			s.cycleRoomGuard()
		}
		data, err := json.Marshal(s.p)
		s.p = preferences{}
		if err != nil || json.Unmarshal(data, &s.p) != nil {
			t.Fatal("bad settings")
		}
		s.restoreK1Light()
		if !s.shaders().Midtones || s.p.BeforeK1Light != nil {
			t.Fatal(s.shaders())
		}
	}
}

func TestK1LightRespectsEngine(t *testing.T) {
	s := k1LightSession()
	s.stockGearSupport = false
	s.enableK1Light()
	if s.p.BeforeK1Light != nil || !maps.Equal(s.settings, k1LightSession().settings) {
		t.Fatal("unsupported")
	}
	s.stockGearSupport = true
	s.enableK1Light()
	s.stockGearSupport = false
	s.restoreK1Light()
	if s.p.BeforeK1Light != nil || !maps.Equal(s.settings, k1LightSession().settings) {
		t.Fatal("rollback")
	}
}
