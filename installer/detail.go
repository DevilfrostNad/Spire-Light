package main

import (
	"strings"

	"spirelight/characters"
)

type modelDetail struct {
	People, Armor, Weapons, Droids bool
	stockHeads                     bool // Resolved per launch. Never serialised with the four switches.
}

// Filter a copy on every launch. The player can re-enable a group or a
// previously imported pack without rebuilding it or losing preferences.
func (s session) effectiveDetail() (modelDetail, bool) {
	if !s.base.Enhanced {
		return modelDetail{}, false
	}
	detail := s.p.Detail
	geometry := s.p.Geometry && !detail.People
	if !s.p.Characters || (!geometry && detail == (modelDetail{})) {
		return detail, geometry
	}
	_, prefix, files := s.portraitSource()
	// Both passes target the same heads and clothing. Filter a request for
	// basic smoothing as People, then restore which pass was requested.
	detail.People = detail.People || geometry
	detail.stockHeads = detail.pauseReplacements(files, strings.TrimSuffix(prefix, "Override/"), s.stockHeadsSupport && !geometry)
	if geometry {
		geometry, detail.People = detail.People, false
	}
	return detail, geometry
}

// Only reset groups that now contain replacement meshes. A texture,
// sidecar or unrelated model must not disable a player's other choices.
// Report the need to check each head at load time. A body replacement
// still pauses People, regardless of inventory iteration order.
func (d *modelDetail) pauseReplacements(files map[string]string, prefix string, keepHeads bool) bool {
	hasHead := false
	prefix += "Override/"
	for path := range files {
		name, ok := strings.CutPrefix(path, prefix)
		if !ok {
			continue
		}
		id, ok := strings.CutSuffix(strings.ToLower(name), ".mdl")
		if !ok {
			continue
		}
		switch {
		case plateID.MatchString(id):
			d.Armor = false
		case strings.HasPrefix(id, "w_"):
			d.Weapons = false
		case strings.HasPrefix(id, "c_drd"), id == "p_hk47", id == "p_t3m3":
			d.Droids = false
		case keepHeads && characters.HeadModel(name):
			hasHead = true
		default:
			d.People = false
		}
	}
	return hasHead && d.People
}

func (d modelDetail) flag() string {
	var enabled []string
	if d.People {
		if d.stockHeads {
			enabled = append(enabled, "people-stock-heads")
		} else {
			enabled = append(enabled, "people")
		}
	}
	if d.Armor {
		enabled = append(enabled, "armor")
	}
	if d.Weapons {
		enabled = append(enabled, "weapons")
	}
	if d.Droids {
		enabled = append(enabled, "droids")
	}
	if len(enabled) == 0 {
		return "off"
	}
	return strings.Join(enabled, ",")
}
