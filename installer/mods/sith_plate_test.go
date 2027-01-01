package mods

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestLocalSithPlate(t *testing.T) {
	root := t.TempDir()
	item, err := AddSithPlate(root)
	check(t, err)
	if item != (Entry{SithPlateID, "Spire Light - Sith Plate", "0.1.0", true}) {
		t.Fatal(item)
	}
	dir := filepath.Join(root, "User", "Addons", item.ID)
	for name, expected := range map[string]string{
		"mod.toml":                        "d87bfffac488d2a59ce1ad861551146f32376554953fbde0b592c612ad2596bc",
		"Override/n_sithsoldier03_rm.tga": "def22b9a117d91b3654f88ba5c90b3eec735cc775d8c443c8f254ff6978f64c0",
	} {
		body, err := os.ReadFile(filepath.Join(dir, name))
		check(t, err)
		if fmt.Sprintf("%x", sha256.Sum256(body)) != expected {
			t.Fatal("differs from tested K1 material", name)
		}
	}
	files, err := os.ReadDir(filepath.Join(dir, "Override"))
	check(t, err)
	if len(files) != 1 || files[0].Name() != "n_sithsoldier03_rm.tga" {
		t.Fatal(files)
	}
	check(t, SetEnabled(root, item.ID, false))
	_, err = AddSithPlate(root)
	rejected(t, err)
	if data, err := Layers(root); err != nil || data != "" {
		t.Fatal("disabled plate reinstalled", data, err)
	}
	check(t, Remove(root, item.ID))
}
