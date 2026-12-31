package mods

import (
	_ "embed"
	"os"
	"path/filepath"
)

const ContainerID = "sl-container-sounds"

//go:embed containers/mod.toml
var containerManifest []byte

//go:embed containers/records/containers.rec.toml
var containerRecords []byte

// AddContainerSounds uses the same two files as the standalone ZIP. Pass
// them through the ordinary import checks and leave any existing ID alone.
// This pack is local, so it never participates in release downloads.
func AddContainerSounds(root string) (Entry, error) {
	dir, err := os.MkdirTemp("", "spire-container-")
	if err != nil {
		return Entry{}, err
	}
	defer os.RemoveAll(dir)
	if err := os.Mkdir(filepath.Join(dir, "records"), 0700); err != nil {
		return Entry{}, err
	}
	if err := os.WriteFile(filepath.Join(dir, "mod.toml"), containerManifest, 0600); err != nil {
		return Entry{}, err
	}
	if err := os.WriteFile(filepath.Join(dir, "records", "containers.rec.toml"), containerRecords, 0600); err != nil {
		return Entry{}, err
	}
	return Import(root, dir)
}
