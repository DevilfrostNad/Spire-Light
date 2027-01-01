package mods

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestPFHA01Zones(t *testing.T) {
	mask, normal := PFHA01Maps()
	if len(mask) != 18+3*256*256 || len(normal) != 18+3*512*512 {
		t.Fatal("unexpected head map sizes")
	}
	for i := 18; i < len(mask); i += 3 {
		m := mask[i]
		if m > 216 || mask[i+1] != 0 || mask[i+2] != 255-m {
			t.Fatal("wrong hair and skin weights")
		}
	}
	for _, sample := range [][3]int{
		{205, 173, 216}, {235, 100, 216}, {128, 206, 3},
		// Muted join under the fringe, full response one row of vertices behind it.
		{137, 187, 32}, {165, 215, 32}, {198, 237, 32}, {151, 165, 216}, {166, 191, 216},
		{42, 220, 0}, {61, 139, 0}, {57, 93, 0}, {17, 109, 0}, {16, 120, 0},
	} {
		x, y := sample[0], sample[1]
		i := 18 + 3*((2*y)*512+2*x)
		if int(mask[18+3*(y*256+x)]) != sample[2] || [3]byte(normal[i:i+3]) == [3]byte{255, 128, 128} {
			t.Fatalf("wrong material or missing relief at %d,%d", x, y)
		}
	}
	for _, box := range [][4]int{
		{122, 115, 165, 136}, {206, 2, 255, 23}, {21, 177, 61, 188}, // eyes, lids, lashes
		{123, 82, 160, 111}, {2, 113, 35, 116}, // teeth and lip opening
		{106, 187, 124, 222}, {198, 22, 253, 80}, // temple and ear
	} {
		for y := box[1] * 2; y < box[3]*2; y++ {
			for x := box[0] * 2; x < box[2]*2; x++ {
				i := 18 + 3*(y*512+x)
				if [3]byte(normal[i:i+3]) != [3]byte{255, 128, 128} || mask[18+3*((y/2)*256+x/2)] != 0 {
					t.Fatalf("protected UV touched at %d,%d", x, y)
				}
			}
		}
	}
}

func TestPFHA01Files(t *testing.T) {
	root := t.TempDir()
	item, err := AddPFHA01(root)
	check(t, err)
	if item != (Entry{PFHA01ID, "Spire Light - PFHA01", "0.1.0", true}) {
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
			"_n.tga":   "c6555882f61dc20ce0ef8669ecbb34570ea4d352ba4466c8448013d739887304",
			"_slp.tga": "5bc3c9bfff0ca57fc3aa414bb7b9a8095a83700b6ee08f402c0cda1b1244bcbd",
		} {
			name := "pfha01" + suffix + kind
			p, err := os.ReadFile(filepath.Join(dir, name))
			check(t, err)
			if sum := sha256.Sum256(p); fmt.Sprintf("%x", sum) != digest {
				t.Fatalf("%s: got %x", name, sum)
			}
		}
	}
}
