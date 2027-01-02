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
	if !item.Enabled || item.ID != CarthHairID || item.Version != "0.2.0" {
		t.Fatal(item)
	}
	dir := filepath.Join(root, "User", "Addons", item.ID)
	for name, pin := range map[string]string{
		"mod.toml":                    "2ee9bce3d481ea4afc91c1f737af1934644db82f3a165a9df1c5e28a3bb6cd35",
		"Override/p_carthh01_n.tga":   "98cd9d81fc3ded2f7f146650361ffa744bde177bd07930d91018d692ce7132fa",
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
	if len(files) != 2 {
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

// Sample the original mask in texture space. A bump outside the solid
// core could put hair detail on the face or on the wrap seam.
func TestCarthReliefStaysInHair(t *testing.T) {
	mask, normals := carthHairMask(), headNormals(carthHairRelief)
	if len(normals) != 18+512*512*3 {
		t.Fatal("bad normal map")
	}
	var moved int
	for y := range 512 {
		for x := range 512 {
			n := 18 + 3*(y*512+x)
			z, b, a := normals[n], normals[n+1], normals[n+2]
			if z == 255 && b == 128 && a == 128 {
				continue
			}
			moved++
			i := 18 + 3*((y/4)*128+x/4)
			if mask[i] != 88 || x == 0 || y == 0 || x == 511 || y == 511 || z < 238 {
				t.Fatalf("normal outside hair or too steep at %d,%d: %d %d %d", x, y, a, b, z)
			}
		}
	}
	if moved < 10000 {
		t.Fatal("missing hair detail", moved)
	}
}
