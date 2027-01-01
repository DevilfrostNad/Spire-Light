package mods

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestPMHB05Zones(t *testing.T) {
	mask, normal := PMHB05Maps()
	if len(mask) != 18+3*256*256 || len(normal) != 18+3*512*512 {
		t.Fatal("unexpected head map sizes")
	}
	faded, full := 0, 0
	for i := 18; i < len(mask); i += 3 {
		m := mask[i]
		if m > 216 || mask[i+1] != 0 || mask[i+2] != 255-m {
			t.Fatal("wrong hair and skin weights")
		}
		if m == 216 {
			full++
		} else if m > 0 {
			faded++
		}
	}
	if full < 4500 || faded < 400 || mask[18+3*(220*256+165)] != 216 {
		t.Fatal("missing hair or feathered transition", full, faded)
	}
	for _, box := range [][4]int{{26, 3, 87, 28}, {128, 170, 156, 192}, {152, 90, 248, 184}} {
		for y := box[1] * 2; y < box[3]*2; y++ {
			for x := box[0] * 2; x < box[2]*2; x++ {
				i := 18 + 3*(y*512+x)
				if [3]byte(normal[i:i+3]) != [3]byte{255, 128, 128} || mask[18+3*((y/2)*256+x/2)] != 0 {
					t.Fatalf("eye, lid or temple touched at %d,%d", x, y)
				}
			}
		}
	}
}

func TestPMHB05Files(t *testing.T) {
	root := t.TempDir()
	item, err := AddPMHB05(root)
	check(t, err)
	if item != (Entry{PMHB05ID, "Spire Light - PMHB05", "0.1.0", true}) {
		t.Fatal(item)
	}
	dir := filepath.Join(root, "User", "Addons", item.ID, "Override")
	files, err := os.ReadDir(dir)
	check(t, err)
	if len(files) != 10 {
		t.Fatal(len(files))
	}
	for _, suffix := range []string{"", "d1", "d2", "d3", "d"} {
		for kind, digest := range map[string]string{
			"_n.tga":   "475f0f795c13f6c910c29d9886c7aada24a209ed4914e59edde2e0c1baced069",
			"_slp.tga": "6da725f903375dbd5f01e239c3a215e220a43899246a293be3493eca5818cef3",
		} {
			name := "pmhb05" + suffix + kind
			p, err := os.ReadFile(filepath.Join(dir, name))
			check(t, err)
			if fmt.Sprintf("%x", sha256.Sum256(p)) != digest {
				t.Fatal(name)
			}
		}
	}
}
