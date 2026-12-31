package mods

import _ "embed"

const ContainerID = "sl-container-sounds"

//go:embed containers/mod.toml
var containerManifest []byte

//go:embed containers/records/containers.rec.toml
var containerRecords []byte

// AddContainerSounds uses the same two files as the standalone ZIP. Pass
// them through the ordinary import checks and leave any existing ID alone.
// This pack is local, so it never participates in release downloads.
func AddContainerSounds(root string) (Entry, error) {
	return importLocalPack(root, containerManifest, "records", "containers.rec.toml", containerRecords)
}
