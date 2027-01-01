package mods

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalCarthHair(t *testing.T) {
	root := t.TempDir()
	item, err := AddCarthHair(root)
	check(t, err)
	if !item.Enabled || item.ID != CarthHairID || item.Version != "0.1.0" {
		t.Fatal(item)
	}
	dir := filepath.Join(root, "User", "Addons", item.ID)
	for name, pin := range map[string]string{
		"mod.toml":                    "194f161db1d032b69be403cd4c6b1856ccd02441be9d03ced7980b6e219bee9a",
		"Override/p_carthh01_slp.tga": "04022cba75573533f76f00f210463254c5f8bbe33fd4a858951ac55419f019f3",
	} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		check(t, err)
		if fmt.Sprintf("%x", sha256.Sum256(data)) != pin {
			t.Fatal("differs from tested material", name)
		}
	}
	files, err := os.ReadDir(filepath.Join(dir, "Override"))
	check(t, err)
	if len(files) != 1 {
		t.Fatal("unexpected override")
	}
	mask := carthHairMask()
	if len(mask) != 18+128*128*3 {
		t.Fatal("TGA length")
	}
	for i := 18; i < len(mask); i += 3 {
		if mask[i] > 88 || mask[i+1] != 0 || int(mask[i])+int(mask[i+2]) != 255 {
			t.Fatal(i)
		}
	}
	check(t, SetEnabled(root, item.ID, false))
	_, err = AddCarthHair(root)
	rejected(t, err)
	layers, err := Layers(root)
	check(t, err)
	if strings.Contains(layers, item.ID) {
		t.Fatal("disabled hair reinstated")
	}
}
