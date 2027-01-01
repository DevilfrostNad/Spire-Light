package mods

import _ "embed"

const (
	ValleyID  = "sl-korriban-valley"
	DunesID   = "sl-tatooine-dunes"
	WalkwayID = "sl-kashyyyk-walk"
	ShadeID   = "sl-kashyyyk-shade"
)

// Each environment is a standalone, optional K1 pack. Keep the
// modules independent in profiles and in the regular load order.

//go:embed valley/mod.toml
var valleyManifest []byte

//go:embed valley/looks/korr_m36aa.toml
var valleyLook []byte

//go:embed dunes/mod.toml
var dunesManifest []byte

//go:embed dunes/looks/tat_m18aa.toml
var dunesLook []byte

//go:embed walkway/mod.toml
var walkwayManifest []byte

//go:embed walkway/looks/kas_m22ab.toml
var walkwayLook []byte

//go:embed shade/mod.toml
var shadeManifest []byte

//go:embed shade/looks/kas_m24aa.toml
var shadeLook []byte

func AddWalkwayLight(root string) (Entry, error) {
	return importLocalPack(root, walkwayManifest, "looks", "kas_m22ab.toml", walkwayLook)
}

func AddShadeLight(root string) (Entry, error) {
	return importLocalPack(root, shadeManifest, "looks", "kas_m24aa.toml", shadeLook)
}

func AddValleyHaze(root string) (Entry, error) {
	return importLocalPack(root, valleyManifest, "looks", "korr_m36aa.toml", valleyLook)
}

func AddDuneHaze(root string) (Entry, error) {
	return importLocalPack(root, dunesManifest, "looks", "tat_m18aa.toml", dunesLook)
}
