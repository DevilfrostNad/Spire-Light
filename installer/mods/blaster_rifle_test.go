package mods

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestBlasterRifleFinish(t *testing.T) {
	for _, tc := range []struct {
		zone         string
		x, y         float64
		rough, metal byte
	}{
		{"body", 30, 25, 145, 95},
		{"grip", 50, 6, 215, 0},
		{"fore-end", 20, 7, 166, 51},
		{"barrel", 36, 40, 108, 155},
		{"muzzle", 61, 25, 108, 155},
		{"rail", 16, 62, 108, 155},
		{"grip edge", 44, 6, 180, 48},
		{"barrel edge", 25, 40, 126, 125},
	} {
		rough, metal := blasterRiflePixel(tc.x*8, tc.y*8)
		if rough != tc.rough || metal != tc.metal {
			t.Errorf("%s: got (%d, %d), want (%d, %d)", tc.zone, rough, metal, tc.rough, tc.metal)
		}
	}
}

func TestBlasterRifleNormals(t *testing.T) {
	data := blasterRifleNormals()
	for _, tc := range []struct {
		zone     string
		col, row int
		bgr      [3]byte
	}{
		{"flat", 40, 40, [3]byte{255, 128, 128}},
		{"grip", 200, 20, [3]byte{254, 147, 128}},
		{"rib crest", 217, 17, [3]byte{254, 127, 111}},
		{"fore-end", 5, 32, [3]byte{253, 128, 107}},
		{"bolt", 152, 25, [3]byte{252, 154, 126}},
		{"rail lower edge", 72, 243, [3]byte{253, 105, 128}},
		{"rail upper edge", 80, 253, [3]byte{253, 150, 128}},
	} {
		i := 18 + 3*(tc.row*256+tc.col)
		if got := [3]byte(data[i : i+3]); got != tc.bgr {
			t.Errorf("%s: BGR %v, want %v", tc.zone, got, tc.bgr)
		}
	}
}

func TestLocalBlasterRifle(t *testing.T) {
	root := t.TempDir()
	item, err := AddBlasterRifle(root)
	check(t, err)
	if item != (Entry{BlasterRifleID, "Spire Light - Blaster Rifle", "0.1.0", true}) {
		t.Fatal(item)
	}
	dir := filepath.Join(root, "User", "Addons", item.ID)
	for name, expected := range map[string]string{
		"mod.toml":                       "3d6202ab8e25259e6b67570ce9efaa63bca4ceaf6fe06ea18f0e67ae781f5be4",
		"Override/w_blstrrfl_001_rm.tga": "51f2acf847fccfab52384bd2500bba10c9b89d5f643417cf07628d6519c4643b",
		"Override/w_blstrrfl_001_n.tga":  "9a45dfa9042d14d8c641a92fc8e639223523cc0a4063912497401529ca26def5",
	} {
		body, err := os.ReadFile(filepath.Join(dir, name))
		check(t, err)
		if sum := sha256.Sum256(body); fmt.Sprintf("%x", sum) != expected {
			t.Fatalf("%s differs from tested K1 material, got %x", name, sum)
		}
	}
	files, err := os.ReadDir(filepath.Join(dir, "Override"))
	check(t, err)
	if len(files) != 2 {
		t.Fatal(files)
	}
	check(t, SetEnabled(root, item.ID, false))
	_, err = AddBlasterRifle(root)
	rejected(t, err)
	if data, err := Layers(root); err != nil || data != "" {
		t.Fatal("disabled rifle pack reinstalled", data, err)
	}
	check(t, Remove(root, item.ID))
}
