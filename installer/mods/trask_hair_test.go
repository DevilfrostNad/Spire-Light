package mods

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTraskHairMask(t *testing.T) {
	mask := traskHairMask()
	if len(mask) != 18+128*128*3 {
		t.Fatal("unexpected mask size")
	}
	for i := 18; i < len(mask); i += 3 {
		if mask[i] > 80 || mask[i+1] != 0 || mask[i+2] != 255-mask[i] {
			t.Fatal("wrong hair and skin weights", i)
		}
	}
	blue := func(x, y int) byte { return mask[18+3*(y*128+x)] }
	if blue(75, 104) != 40 || blue(75, 112) != 80 {
		t.Fatal("missing crown or feathered transition")
	}
	// Check the filter footprint on both UV copies of the temple seam.
	for _, p := range [][2]int{{54, 95}, {122, 99}, {67, 91}, {119, 90}, {72, 96}, {126, 88}} {
		for y := p[1] - 1; y <= p[1]+1; y++ {
			for x := p[0] - 1; x <= p[0]+1; x++ {
				if blue(x, y) != 0 {
					t.Fatalf("hair weight at temple seam %d,%d", x, y)
				}
			}
		}
	}
}

func TestLocalTraskHair(t *testing.T) {
	root := t.TempDir()
	item, err := AddTraskHair(root)
	check(t, err)
	if item != (Entry{TraskHairID, "Spire Light - Trask - Hair", "0.1.0", true}) {
		t.Fatal(item)
	}
	dir := filepath.Join(root, "User", "Addons", item.ID, "Override")
	files, err := os.ReadDir(dir)
	check(t, err)
	if len(files) != 1 || files[0].Name() != "n_traskh_slp.tga" {
		t.Fatal("unexpected override", files)
	}
	mask, err := os.ReadFile(filepath.Join(dir, files[0].Name()))
	check(t, err)
	if sum := sha256.Sum256(mask); fmt.Sprintf("%x", sum) != "53c435abb16476e7eae8371148b1944429bafce892c03afe2ac11c9b45909227" {
		t.Fatalf("mask differs from tested crown: %x", sum)
	}
	check(t, SetEnabled(root, item.ID, false))
	_, err = AddTraskHair(root)
	rejected(t, err)
	layers, err := Layers(root)
	check(t, err)
	if strings.Contains(layers, item.ID) {
		t.Fatal("disabled Trask hair reinstated")
	}
}
