package mods

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestLocalForgeConsole(t *testing.T) {
	root := t.TempDir()
	item, err := AddForgeConsole(root)
	check(t, err)
	if item != (Entry{ForgeID, "Spire Light - Forge Console", "0.1.0", true}) {
		t.Fatal(item)
	}
	dir := filepath.Join(root, "User", "Addons", item.ID)
	files, err := os.ReadDir(filepath.Join(dir, "Override"))
	check(t, err)
	if len(files) != 1 || files[0].Name() != "lsf_scre01_e.tga" {
		t.Fatal(files)
	}
	for name, expected := range map[string]string{
		"mod.toml":                  "65798a10e715c63d9e87e26b2bc0cf7a8b4a1eb702675834487f9df821cdbd95",
		"Override/lsf_scre01_e.tga": "1c6cc40b308438148be0f3e06db48ce465ef58d6a81a9117dea40d7facef984d",
	} {
		body, err := os.ReadFile(filepath.Join(dir, name))
		check(t, err)
		if filepath.Ext(name) == ".tga" {
			checkForgeGlow(t, body)
		}
		if sum := sha256.Sum256(body); fmt.Sprintf("%x", sum) != expected {
			t.Fatalf("%s differs from tested K1 material, got %x", name, sum)
		}
	}
	check(t, SetEnabled(root, item.ID, false))
	_, err = AddForgeConsole(root)
	rejected(t, err)
	if data, err := Layers(root); err != nil || data != "" {
		t.Fatal("disabled Forge pack reinstalled", data, err)
	}
	check(t, Remove(root, item.ID))
}

func checkForgeGlow(t *testing.T, data []byte) {
	t.Helper()
	header := [18]byte{2: 2, 13: 1, 15: 1, 16: 24}
	if len(data) != 18+3*256*256 || [18]byte(data[:18]) != header {
		t.Fatal("expected a bottom-up 256x256 true-colour TGA")
	}
	// Each region includes the one-pixel falloff around its lamp.
	// The glyphs, gaps between buttons and all other texels must stay black.
	for y := range 256 {
		for x := range 256 {
			i := 18 + 3*(y*256+x)
			bgr := [3]byte(data[i : i+3])
			indicator := x >= 240 && x <= 251 && (y >= 126 && y <= 135 || y >= 193 && y <= 201 || y >= 220 && y <= 228)
			keys := x >= 204 && x <= 232 && (y >= 7 && y <= 29 && x != 219 || y >= 31 && y <= 43)
			if indicator || keys {
				if bgr[2] <= bgr[1] || bgr[1] < bgr[0] || bgr[2] > 120 {
					t.Fatalf("unexpected lamp at (%d,%d): BGR %v", x, y, bgr)
				}
			} else if bgr != [3]byte{} {
				t.Fatalf("emission outside lamp at (%d,%d): BGR %v", x, y, bgr)
			}
		}
	}
}
