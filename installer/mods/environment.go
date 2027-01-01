package mods

import _ "embed"

const (
	ValleyID = "sl-korriban-valley"
	DunesID  = "sl-tatooine-dunes"
)

// Each environment is a standalone, optional K1 pack. Keep the two
// modules independent in profiles and in the regular load order.

//go:embed valley/mod.toml
var valleyManifest []byte

//go:embed valley/looks/korr_m36aa.toml
var valleyLook []byte

//go:embed dunes/mod.toml
var dunesManifest []byte

//go:embed dunes/looks/tat_m18aa.toml
var dunesLook []byte

func AddValleyHaze(root string) (Entry, error) {
	return importLocalPack(root, valleyManifest, "looks", "korr_m36aa.toml", valleyLook)
}

func AddDuneHaze(root string) (Entry, error) {
	return importLocalPack(root, dunesManifest, "looks", "tat_m18aa.toml", dunesLook)
}
