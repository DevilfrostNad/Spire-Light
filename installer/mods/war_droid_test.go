package mods

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestLocalWarDroid(t *testing.T) {
	root := t.TempDir()
	item, err := AddWarDroid(root)
	check(t, err)
	if item != (Entry{WarDroidID, "Spire Light - War Droid", "0.1.0", true}) {
		t.Fatal(item)
	}
	dir := filepath.Join(root, "User", "Addons", item.ID)
	for name, expected := range map[string]string{
		"mod.toml":                   "75b2eb9ad0986edd6a0eb6eb85a6962f110bc2a52620d4ce5700f409f906ae3d",
		"Override/c_drdwar04_rm.tga": "24cf2eaaa787d5c97302eb618f864408ecba8ca98ec24b77040d3293cf0bfaff",
	} {
		body, err := os.ReadFile(filepath.Join(dir, name))
		check(t, err)
		if fmt.Sprintf("%x", sha256.Sum256(body)) != expected {
			t.Fatal("differs from tested K1 material", name)
		}
	}
	files, err := os.ReadDir(filepath.Join(dir, "Override"))
	check(t, err)
	if len(files) != 1 || files[0].Name() != "c_drdwar04_rm.tga" {
		t.Fatal(files)
	}
	check(t, SetEnabled(root, item.ID, false))
	_, err = AddWarDroid(root)
	rejected(t, err)
	if data, err := Layers(root); err != nil || data != "" {
		t.Fatal("disabled droid pack reinstalled", data, err)
	}
	check(t, Remove(root, item.ID))
}
