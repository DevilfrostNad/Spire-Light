package main

import (
	"strings"

	"spirelight/characters"
)

type modelDetail struct {
	People, Armor, Weapons, Droids     bool
	stockHeads, stockPeople, stockOnly bool // Resolved per launch. Never serialised with the four switches.
}

// Call only with a variant verified against the complete player manifest.
func supportsStockHeads(variant string) bool {
	return variant == stockHeadsVersion || variant == stockPeopleVersion || supportsStockGear(variant)
}

func supportsStockGear(variant string) bool {
	return variant == stockGearVersion || variant == clipCatalogVersion
}

// Filter a copy on every launch. The player can re-enable a group or a
// previously imported pack without rebuilding it or losing preferences.
func (s session) effectiveDetail() (modelDetail, bool) {
	if !s.base.Enhanced {
		return modelDetail{}, false
	}
	detail := s.p.Detail
	geometry := s.p.Geometry && !detail.People
	if s.stockGearSupport {
		// Dev.16 checks the resolved model pair in every selected group,
		// including layers the launcher cannot inventory (e.g. K1R).
		detail.stockOnly = detail != (modelDetail{})
		if geometry && s.p.Characters {
			// Basic smoothing has no per-model filter. Test its eligibility
			// separately so a replacement never pauses a detail group.
			_, prefix, files := s.portraitSource()
			basic := modelDetail{People: true}
			basic.pauseReplacements(files, strings.TrimSuffix(prefix, "Override/"), false, false)
			geometry = basic.People
		}
		return detail, geometry
	}
	if !s.p.Characters || (!geometry && detail == (modelDetail{})) {
		return detail, geometry
	}
	_, prefix, files := s.portraitSource()
	// Both passes target the same heads and clothing. Filter a request for
	// basic smoothing as People, then restore which pass was requested.
	detail.People = detail.People || geometry
	detail.pauseReplacements(files, strings.TrimSuffix(prefix, "Override/"),
		s.stockHeadsSupport && !geometry, s.stockPeopleSupport && !geometry)
	if geometry {
		geometry, detail.People = detail.People, false
	}
	return detail, geometry
}

// Only reset groups that now contain replacement meshes. A texture,
// sidecar or unrelated model must not disable a player's other choices.
// Dev.14 can protect individual heads. Dev.15 can check the body too.
// Unknown people meshes need the same protection as clothing.
func (d *modelDetail) pauseReplacements(files map[string]string, prefix string, keepHeads, keepPeople bool) {
	var hasHead, hasBody bool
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
		case keepPeople:
			hasBody = true
		default:
			d.People = false
		}
	}
	// Combined imports always use the stricter mode, in either scan order.
	d.stockPeople = d.People && hasBody
	d.stockHeads = d.People && hasHead && !hasBody
}

func (d modelDetail) flag() string {
	var enabled []string
	if d.People {
		if d.stockPeople {
			enabled = append(enabled, "people-stock-only")
		} else if d.stockHeads {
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
	if d.stockOnly {
		enabled = append(enabled, "stock-only")
	}
	return strings.Join(enabled, ",")
}
