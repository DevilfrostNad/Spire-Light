package main

import "strings"

type modelDetail struct {
	People, Armor, Weapons, Droids bool
}

// Only reset groups that now contain replacement meshes. A texture,
// sidecar or unrelated model must not disable a player's other choices.
func (d *modelDetail) pauseReplacements(files map[string]string, prefix string) {
	for path := range files {
		name, ok := strings.CutPrefix(path, prefix+"Override/")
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
		default:
			d.People = false
		}
	}
}

func (d modelDetail) flag() string {
	var enabled []string
	if d.People {
		enabled = append(enabled, "people")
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
