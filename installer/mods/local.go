package mods

import (
	"bytes"
	"os"
	"path/filepath"
)

const PassageID = "sl-taris-passage"

const passageManifest = `[mod]
id = "sl-taris-passage"
name = "Spire Light - Undercity passage (dim)"
version = "0.1.0"
game = "k1"
engine_api = "0.4"
tier = 1
description = "Local trial of a constant light level in one Undercity passage."
authors = ["Spire Light"]

[capabilities]
assets = true
`

// AddPassageLight reproduces testing/taris/passage.py --level dim. The only
// asset is a 4x4 BGR24 swatch for the missing lightmap behind the lift gate.
func AddPassageLight(root string) (Entry, error) {
	header := []byte{0, 0, 2, 0, 0, 0, 0, 0, 0, 0, 0, 0, 4, 0, 4, 0, 24, 0}
	tga := append(header, bytes.Repeat([]byte{20, 16, 16}, 16)...)
	return importLocalPack(root, []byte(passageManifest), "Override", "m04aa_04a_a0002i.tga", tga)
}

// All names here are fixed by the launcher. Ordinary import checks apply,
// including the check for an existing manual installation of the same ID.
func importLocalPack(root string, manifest []byte, sub, name string, body []byte) (Entry, error) {
	return importLocalFiles(root, manifest, sub, map[string][]byte{name: body})
}

func importLocalFiles(root string, manifest []byte, sub string, files map[string][]byte) (Entry, error) {
	dir, err := os.MkdirTemp("", "spire-local-pack-")
	if err != nil {
		return Entry{}, err
	}
	defer os.RemoveAll(dir)
	if err := os.Mkdir(filepath.Join(dir, sub), 0700); err != nil {
		return Entry{}, err
	}
	if err := os.WriteFile(filepath.Join(dir, "mod.toml"), manifest, 0600); err != nil {
		return Entry{}, err
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, sub, name), body, 0600); err != nil {
			return Entry{}, err
		}
	}
	return Import(root, dir)
}
