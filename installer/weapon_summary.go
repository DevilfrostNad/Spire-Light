package main

import (
	"strings"

	"spirelight/characters"
)

// Count installed names only. A matching stem groups the files in the
// inventory, but does not tell us which texture a replacement mesh uses.
func weaponCounts(files map[string]string) (models, texturesOnly int) {
	type parts struct{ mdl, mdx, diffuse bool }
	weapons := make(map[string]parts)
	for rel := range files {
		name, ok := strings.CutPrefix(rel, "Override/")
		if !ok || !characters.IsWeaponBase(name) {
			continue
		}
		stem, ext, _ := strings.Cut(strings.ToLower(name), ".")
		p := weapons[stem]
		switch ext {
		case "mdl":
			p.mdl = true
		case "mdx":
			p.mdx = true
		case "tga", "tpc":
			p.diffuse = true
		}
		weapons[stem] = p
	}
	for _, p := range weapons {
		if p.mdl && p.mdx {
			models++
		} else if p.diffuse {
			texturesOnly++
		}
	}
	return
}
