package mods

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestLocalBastilaSuit(t *testing.T) {
	root := t.TempDir()
	item, err := AddBastilaSuit(root)
	check(t, err)
	if item != (Entry{BastilaSuitID, "Spire Light - Bastila Suit", "0.1.0", true}) {
		t.Fatal(item)
	}
	dir := filepath.Join(root, "User", "Addons", item.ID)
	for name, expected := range map[string]string{
		"mod.toml":                      "41f8f8102d8e5fcc957f3d6ce25d7355a9319d1637796efb2a9147c176fb6abd",
		"Override/p_bastilabb01_rm.tga": "e488389de68a56c402da56a3699f99c2555fc38be3fb14554db936b905f4808a",
		"Override/p_bastilabb01_n.tga":  "cf15dc5a256d4815a7b8aa4a28fabbe340bf11a84e980de1e3b555469e420ebe",
	} {
		body, err := os.ReadFile(filepath.Join(dir, name))
		check(t, err)
		if fmt.Sprintf("%x", sha256.Sum256(body)) != expected {
			t.Fatalf("%s differs from tested K1 material, got %x", name, sha256.Sum256(body))
		}
	}
	files, err := os.ReadDir(filepath.Join(dir, "Override"))
	check(t, err)
	if len(files) != 2 {
		t.Fatal(files)
	}
	check(t, SetEnabled(root, item.ID, false))
	_, err = AddBastilaSuit(root)
	rejected(t, err)
	if data, err := Layers(root); err != nil || data != "" {
		t.Fatal("disabled suit pack reinstalled", data, err)
	}
	check(t, Remove(root, item.ID))
}
