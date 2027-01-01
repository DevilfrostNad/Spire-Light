package mods

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalRepublicTrim(t *testing.T) {
	root := t.TempDir()
	item, err := AddRepublicTrim(root)
	check(t, err)
	if item != (Entry{RepublicTrimID, "Spire Light - Republic Trim", "0.1.0", true}) {
		t.Fatal(item)
	}
	dir := filepath.Join(root, "User", "Addons", item.ID)
	for name, pin := range map[string]string{
		"mod.toml":                    "d663844e9b1fe4e3d82b974b9307265986db30722b3a310e4d8a52f796281571",
		"Override/n_repsold01_rm.tga": "b1c9ef733ce7db29df9c2a2e30107730b0644308ec04a9f5188e28107ab9eba8",
	} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		check(t, err)
		if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != pin {
			t.Fatalf("%s SHA-256 = %s, want %s", name, got, pin)
		}
	}
	files, err := os.ReadDir(filepath.Join(dir, "Override"))
	check(t, err)
	if len(files) != 1 || files[0].Name() != "n_repsold01_rm.tga" {
		t.Fatal("expected only the uniform material map")
	}
	check(t, SetEnabled(root, item.ID, false))
	_, err = AddRepublicTrim(root)
	rejected(t, err)
	layers, err := Layers(root)
	check(t, err)
	if strings.Contains(layers, item.ID) {
		t.Fatal("duplicate import enabled disabled trim")
	}
	check(t, SetEnabled(root, item.ID, true))
	layers, err = Layers(root)
	check(t, err)
	if !strings.Contains(layers, item.ID) {
		t.Fatal("trim missing after re-enabling")
	}
	check(t, Remove(root, item.ID))
	again, err := AddRepublicTrim(root)
	check(t, err)
	if again != item {
		t.Fatal(again)
	}
}
