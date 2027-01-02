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

func TestRoomContrastKeepsExistingProfilesAndRestoresAfterPause(t *testing.T) {
	s := session{settings: discover.Settings("high")}
	s.base.Enhanced, s.edgeSupport = true, true
	s.settings[roomFill.key], s.settings["display.lighting"] = "0.35", "enhanced"
	orig := maps.Clone(s.settings)
	check := func(status string, room, contrast bool) {
		t.Helper()
		label, hint := s.roomGuardLabel()
		g := s.shaders()
		if label != status || hint == "" || g.Room != room || g.Contrast != contrast {
			t.Fatal(label, hint, g)
		}
	}
	check("Нет", false, false)
	s.cycleRoomGuard()
	check("Да", true, false)
	s.cycleRoomGuard()
	check("Контраст", true, true)
	s.settings[roomFill.key] = "0.00"
	check("Пауза", true, false)
	s.settings[roomFill.key] = "0.70"
	check("Контраст", true, true)
	s.settings[roomFill.key] = "0.35"
	s.settings["display.lighting"] = "classic"
	check("Пауза", true, false)
	s.settings["display.lighting"] = "enhanced"
	check("Контраст", true, true)
	s.cycleRoomGuard()
	check("Полутона", true, true)
	if !s.shaders().Midtones {
		t.Fatal("missing midtone recovery")
	}
	s.settings[roomFill.key] = "0.00"
	check("Пауза", true, false)
	if s.shaders().Midtones {
		t.Fatal("midtones active without fill")
	}
	s.settings[roomFill.key] = "0.35"
	check("Полутона", true, true)
	s.cycleRoomGuard()
	check("Нет", false, false)
	if s.p.RoomMidtones || s.shaders().Midtones {
		t.Fatal("midtones not reset")
	}
	s.edgeSupport = false
	s.cycleRoomGuard()
	check("Да", true, false)
	s.cycleRoomGuard()
	check("Нет", false, false)
	if !maps.Equal(orig, s.settings) || s.p.RoomContrast {
		t.Fatal("room guard changed the game settings or retained the extra pass")
	}
}

func TestMetalFillRequiresLightAndRoomLevel(t *testing.T) {
	s := session{settings: discover.Settings("high")}
	s.base.Enhanced, s.edgeSupport = true, true
	s.settings[roomFill.key] = "0.35"
	if status, _ := s.metalLabel(); status != "Выкл." || s.shaders().Metal {
		t.Fatal("enabled by default")
	}
	s.p.MetalFill = true
	for _, c := range []struct {
		enhanced, supported  bool
		light, value, status string
	}{
		{true, true, "enhanced", "0.35", "Вкл."},
		{true, true, "baked", "0.70", "Вкл."},
		{true, true, "classic", "0.70", "На паузе"},
		{true, true, "enhanced", "0.00", "На паузе"},
		{true, true, "enhanced", "1.45", "На паузе"},
		{true, true, "enhanced", "", "На паузе"},
		{true, false, "enhanced", "0.35", "Недоступно"},
		{false, true, "enhanced", "0.35", "Недоступно"},
		{true, true, "enhanced", "0.70", "Вкл."},
	} {
		s.base.Enhanced, s.edgeSupport = c.enhanced, c.supported
		s.settings["display.lighting"], s.settings[roomFill.key] = c.light, c.value
		orig := maps.Clone(s.settings)
		for _, room := range []bool{false, true} {
			s.p.RoomGuard = room
			guards := s.shaders()
			status, hint := s.metalLabel()
			if status != c.status || hint == "" || guards.Metal != (c.status == "Вкл.") ||
				guards.Room != room || !s.p.MetalFill || !maps.Equal(orig, s.settings) {
				t.Fatalf("unexpected state for %+v: %s %+v", c, status, guards)
			}
		}
	}
}

func TestFaceFillDependencies(t *testing.T) {
	s := session{settings: discover.Settings("high")}
	s.base.Enhanced, s.edgeSupport = true, true
	s.settings[roomFill.key] = "0.35"
	s.setPortraits(true)
	if status, _ := s.faceLabel(); status != "Выкл." || s.shaders().Face {
		t.Fatal("enabled by default")
	}
	s.p.FaceFill = true
	for _, c := range []struct {
		enhanced, supported, portraits bool
		pbr, light, level, status      string
	}{
		{true, true, true, "true", "enhanced", "0.35", "Вкл."},
		{true, true, true, "true", "baked", "0.70", "Вкл."},
		{true, true, true, "true", "enhanced", "0.00", "На паузе"},
		{true, true, true, "true", "enhanced", "0.45", "На паузе"},
		{true, true, true, "true", "classic", "0.35", "На паузе"},
		{true, true, true, "false", "enhanced", "0.35", "На паузе"},
		{true, true, false, "true", "enhanced", "0.35", "На паузе"},
		{true, false, true, "true", "enhanced", "0.35", "Недоступно"},
		{false, true, true, "true", "enhanced", "0.35", "Недоступно"},
	} {
		s.base.Enhanced, s.edgeSupport, s.p.Portraits = c.enhanced, c.supported, c.portraits
		s.settings["display.lighting"], s.settings["display.pbr"], s.settings[roomFill.key] = c.light, c.pbr, c.level
		orig := maps.Clone(s.settings)
		status, hint := s.faceLabel()
		g := s.shaders()
		if status != c.status || (status == "На паузе" && hint == "") || g.Face != (status == "Вкл.") ||
			!s.p.FaceFill || g.Room || g.Metal || !maps.Equal(orig, s.settings) {
			t.Fatalf("unexpected state for %+v: %s %+v", c, status, g)
		}
	}
}

func TestHairFillIndependent(t *testing.T) {
	s := session{settings: discover.Settings("high")}
	s.base.Enhanced, s.edgeSupport = true, true
	s.settings[roomFill.key] = "0.35"
	s.setPortraits(true)
	if s.shaders().Hair {
		t.Fatal("default changed")
	}
	s.p.HairFill = true
	s.p.MaskFill = true
	if g := s.shaders(); !g.Hair || g.Masked || g.Face {
		t.Fatal(g)
	}
	s.p.FaceFill = true
	if g := s.shaders(); !g.Hair || !g.Masked || !g.Face {
		t.Fatal(g)
	}
	s.p.FaceFill = false
	s.settings[roomFill.key] = "0.00"
	if s.hairFill() || !s.p.HairFill {
		t.Fatal("zero light")
	}
	s.settings[roomFill.key] = "0.70"
	s.setPBR(false)
	if s.hairFill() || !s.p.HairFill {
		t.Fatal("PBR disabled")
	}
	s.setPBR(true)
	s.setPortraits(true)
	if !s.hairFill() {
		t.Fatal("profile did not resume")
	}
	s.edgeSupport = false
	if s.hairFill() {
		t.Fatal("unsupported player")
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
