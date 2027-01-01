package mods

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestLocalHawkPanels(t *testing.T) {
	root := t.TempDir()
	item, err := AddHawkPanels(root)
	check(t, err)
	if item != (Entry{HawkID, "Spire Light - Ebon Hawk Panels", "0.1.0", true}) {
		t.Fatal(item)
	}
	dir := filepath.Join(root, "User", "Addons", item.ID)
	for name, expected := range map[string]string{
		"mod.toml":                   "d307a5328d092b536615d0cf2a8187110f94ee6637fded81602a7416ac636905",
		"Override/leh_panel01_e.tga": "62ad3eaa9d3d1b5231c98e428235f09617caba596a08316b227016aa0c48ec38",
		"Override/leh_scre01_e.tga":  "f68ec7a7fc764a8158b845345a9811bb6d8b758c988ff5f88dcdcc0ca99b16c6",
		"Override/leh_scre02_e.tga":  "65d3662bb514108fac8e2b220a9ad0a864486c69c0b072d80e2c77641149d60f",
		"Override/leh_scre03_e.tga":  "99749b6a487773db43b953f2f426f98e8818b9ffa9acc0639c67e8f1adc50586",
	} {
		body, err := os.ReadFile(filepath.Join(dir, name))
		check(t, err)
		if fmt.Sprintf("%x", sha256.Sum256(body)) != expected {
			t.Fatal("differs from tested K1 material", name)
		}
	}
	files, err := os.ReadDir(filepath.Join(dir, "Override"))
	check(t, err)
	if len(files) != 4 {
		t.Fatal(files)
	}
	check(t, SetEnabled(root, item.ID, false))
	_, err = AddHawkPanels(root)
	rejected(t, err)
	if data, err := Layers(root); err != nil || data != "" {
		t.Fatal("disabled panel pack reinstalled", data, err)
	}
	check(t, Remove(root, item.ID))
}
