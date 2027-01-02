package main

// Only the lighting controls touched by this action belong here. In particular,
// never copy installation paths, a whole profile or game-owned settings. The
// previous values survive a restart and are immutable across session copies.
type lightBackup struct {
	Lighting, PBR, Lift, Preset        *string
	Portraits, Face, Hair, Masked      bool
	Room, Contrast, Midtones, Lightmap bool
}

func (s session) lightBackup() lightBackup {
	read := func(key string) *string {
		if v, ok := s.settings["display."+key]; ok {
			return &v
		}
		return nil
	}
	p := s.p
	return lightBackup{
		Lighting: read("lighting"), PBR: read("pbr"), Lift: read("dark_room_light"), Preset: read("preset"),
		Portraits: p.Portraits, Face: p.FaceFill, Hair: p.HairFill, Masked: p.MaskFill,
		Room: p.RoomGuard, Contrast: p.RoomContrast, Midtones: p.RoomMidtones, Lightmap: p.LightmapGuard,
	}
}

func (s session) supportsK1Light() bool {
	return s.base.Enhanced && s.edgeSupport && s.stockGearSupport
}

func (s *session) enableK1Light() {
	if !s.supportsK1Light() || s.p.BeforeK1Light != nil {
		return
	}
	saved := s.lightBackup()
	s.p.BeforeK1Light = &saved
	// Reuse the normal dependencies. Do not switch a baked install to enhanced.
	s.setPortraits(true)
	if !s.fillSupported() {
		s.settings["display.dark_room_light"] = "0.35"
		s.settings["display.preset"] = "custom"
	}
	p := &s.p
	p.FaceFill, p.HairFill, p.MaskFill = true, true, true
	p.RoomGuard, p.RoomContrast, p.RoomMidtones, p.LightmapGuard = true, true, false, true
}

func (s *session) restoreK1Light() {
	b := s.p.BeforeK1Light
	if b == nil {
		return
	}
	// A selector edited in KJK after enabling the group takes precedence.
	// Only undo overrides we actually made, including keys formerly absent.
	restore := func(key, applied string, previous *string) {
		key = "display." + key
		if s.settings[key] != applied {
			return
		}
		if previous == nil {
			delete(s.settings, key)
		} else {
			s.settings[key] = *previous
		}
	}
	changed := false
	if b.Lighting == nil || (*b.Lighting != "baked" && *b.Lighting != "enhanced") {
		restore("lighting", "enhanced", b.Lighting)
		changed = true
	}
	if b.PBR == nil || *b.PBR != "true" {
		restore("pbr", "true", b.PBR)
		changed = true
	}
	if b.Lift == nil || (*b.Lift != "0.35" && *b.Lift != "0.70") {
		restore("dark_room_light", "0.35", b.Lift)
		changed = true
	}
	if changed {
		restore("preset", "custom", b.Preset)
	}
	p := &s.p
	p.Portraits = p.Portraits && b.Portraits && s.canUsePortraits()
	p.FaceFill = p.FaceFill && b.Face
	p.HairFill = p.HairFill && b.Hair
	p.MaskFill = p.MaskFill && b.Masked
	// Treat the guard as one selector. Only undo the preset's own mode.
	if p.RoomGuard && p.RoomContrast && !p.RoomMidtones {
		p.RoomGuard, p.RoomContrast, p.RoomMidtones = b.Room, b.Contrast, b.Midtones
	}
	p.LightmapGuard = p.LightmapGuard && b.Lightmap
	p.BeforeK1Light = nil
}
