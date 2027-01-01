package mods

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestPFHC01Zones(t *testing.T) {
	mask, normals := PFHC01Maps()
	if len(mask) != 18+3*256*256 || len(normals) != 18+3*512*512 {
		t.Fatal("unexpected PFHC01 map sizes")
	}
	for i := 18; i < len(mask); i += 3 {
		if mask[i] > 216 || mask[i+1] != 0 || mask[i+2] != 255-mask[i] {
			t.Fatalf("invalid hair/skin blend at pixel %d", (i-18)/3)
		}
	}
	for _, tc := range []struct {
		zone string
		x, y int
		blue byte
	}{
		{"cheek", 55, 125, 0},
		{"eye", 161, 22, 0},
		{"hairline", 168, 90, 88},
		{"hair", 196, 168, 216},
		{"fringe", 123, 231, 216},
	} {
		if got := mask[18+3*(256*tc.y+tc.x)]; got != tc.blue {
			t.Errorf("%s hair weight %d, want %d", tc.zone, got, tc.blue)
		}
	}
	for _, tc := range []struct {
		zone           string
		x0, y0, x1, y1 int
	}{
		{"eyes", 160, 0, 188, 48},
		{"lids", 174, 0, 256, 31},
		{"forehead seam", 0, 184, 10, 224},
		{"background", 0, 0, 150, 55},
	} {
		for row := 2 * tc.y0; row < 2*tc.y1; row++ {
			for col := 2 * tc.x0; col < 2*tc.x1; col++ {
				i := 18 + 3*(512*row+col)
				if got := [3]byte(normals[i : i+3]); got != [3]byte{255, 128, 128} {
					t.Fatalf("%s normal at (%d, %d): BGR %v", tc.zone, col, row, got)
				}
			}
		}
	}
}

func TestLocalPFHC01(t *testing.T) {
	root := t.TempDir()
	item, err := AddPFHC01(root)
	check(t, err)
	if item != (Entry{PFHC01ID, "Spire Light - PFHC01", "0.1.0", true}) {
		t.Fatal(item)
	}
	dir := filepath.Join(root, "User", "Addons", item.ID)
	verify := func(name, expected string) {
		t.Helper()
		body, err := os.ReadFile(filepath.Join(dir, name))
		check(t, err)
		if sum := sha256.Sum256(body); fmt.Sprintf("%x", sum) != expected {
			t.Fatalf("%s differs from tested K1 material, got %x", name, sum)
		}
	}
	verify("mod.toml", "1e74e13da8ec323878ccd305aa3441fcc9de17f9ae8c8f38b70bb3fde183e449")
	for _, name := range []string{"pfhc01", "pfhc01d1", "pfhc01d2", "pfhc01d3", "pfhc01d"} {
		verify("Override/"+name+"_slp.tga", "d6803811563766668eddd608e89c56130732f2d152031595a410f665956f143e")
		verify("Override/"+name+"_n.tga", "05f155d8967bbbcbffaffb5729b7ba9e18acef68c0d55d09f15ba9913d63fc83")
	}
	files, err := os.ReadDir(filepath.Join(dir, "Override"))
	check(t, err)
	if len(files) != 10 {
		t.Fatal(files)
	}
	check(t, SetEnabled(root, item.ID, false))
	_, err = AddPFHC01(root)
	rejected(t, err)
	if data, err := Layers(root); err != nil || data != "" {
		t.Fatal("disabled PFHC01 pack reinstalled", data, err)
	}
	check(t, Remove(root, item.ID))
}
