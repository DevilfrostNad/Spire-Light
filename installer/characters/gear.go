package characters

import (
	"regexp"
	"strings"
)

// Only the K1 variants with known diffuse names. In particular a weapon's
// three-digit number is part of both names. Do not match saber blades, icons,
// effects, arbitrary W_* models, or the K2 version of T3-M4 (P_T3M4).
const (
	armorModels   = `p[fm]b[c-h][sml]|n_sithsoldier`
	armorTextures = `p[fm]b(?:[cfh]0[1-7]|[de]0[1-8]|g0[1-6])|n_(?:sithsoldier|mandalorian)0[1-3]`

	robeModels   = `p[fm]bi[sml]`
	robeTextures = `p[fm]bi0[1-4]`

	weaponNames = `w_(?:(?:blstrpstl|blstrrfl|blstrcrbn|hvyblstr|lngswrd)_00[1-5]|(?:rptnblstr|shortswrd)_00[1-3]|hvrptbltr_00[12]|vbroswrd_00[1-6]|vbroshort_00[1-4])`

	droidModels   = `p_(?:hk47|t3m3)|c_drd(?:prot|war|astro|probe|sentry|assassin)`
	droidTextures = `p_(?:hk47|t3m3)_01|c_drd(?:prot0[1-4]|war0[1-5]|astro0[1-3]|(?:probe|sentry|assassin)01)`
)

func gearFamily(name, models, textures string) rule {
	pattern := `^(?:(?:` + models + `)\.md[lx]|(?:` + textures + `)(?:_n|_rm|_h|_e)?\.(?:tga|tpc|txi))$`
	return rule{name, regexp.MustCompile(pattern), []string{"gear"}}
}

// IsWeaponBase reports whether an Override basename is a supported K1
// weapon model component or diffuse texture, excluding TXI and extra maps.
func IsWeaponBase(name string) bool {
	name = strings.ToLower(name)
	stem, ext, _ := strings.Cut(name, ".")
	_, companion := companionBase(stem)
	return !companion && ext != "txi" && classify("gear", "", name) == "weapons"
}

// Called only for a stem accepted by gearFamily. K1's three sizes of each
// armour or robe share one texture set (PMBIS, PMBIM, PMBIL all use PMBI01 etc.).
// Model-only and texture-only replacements work, but never combine files
// for the same set from different variant directories.
func gearRoot(family, stem string) string {
	if base, ok := companionBase(stem); ok {
		stem = base
	}
	switch {
	case family == "weapons":
		return stem
	case family == "robes" || (family == "armor" && stem[0] == 'p'):
		return stem[:4]
	case strings.HasPrefix(stem, "p_"):
		return strings.TrimSuffix(stem, "_01")
	default:
		return strings.TrimRight(stem, "0123456789")
	}
}

// Gear takes loose files only. K1 character packs can use TSLPatcher.
var gearPatcherFolder = regexp.MustCompile(`(?:^|[^a-z0-9])tslpatcher(?:$|[^a-z0-9])`)
