package mods

import (
	"crypto/sha256"
	"fmt"
	"math"
	"testing"
)

func TestPlayerIrisRelief(t *testing.T) {
	for _, tc := range []struct {
		name         string
		maps         func() ([]byte, []byte)
		relief       func(headUV, float64, float64) (float64, float64)
		x, y, radius float64
		previous     string
	}{
		{"pfha01", PFHA01Maps, pfha01Relief, 144.8, 135.45, 10, "c6555882f61dc20ce0ef8669ecbb34570ea4d352ba4466c8448013d739887304"},
		{"pmhb05", PMHB05Maps, pmhb05Relief, 86.35, 3.55, 19, "475f0f795c13f6c910c29d9886c7aada24a209ed4914e59edde2e0c1baced069"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mask, normals := tc.maps()
			// A zero slope at each fold avoids a change of sign at the iris centre.
			if u, v := tc.relief(headUV{tc.x, tc.y}, 0, 0); u != 0 || v != 0 {
				t.Fatalf("centre slopes %g, %g", u, v)
			}
			if u, v := tc.relief(headUV{tc.x - 3, tc.y}, 0, 0); u >= 0 || v != 0 {
				t.Fatalf("horizontal slopes %g, %g", u, v)
			}
			if u, v := tc.relief(headUV{tc.x, tc.y + 3}, 0, 0); u != 0 || v <= 0 {
				t.Fatalf("vertical slopes %g, %g", u, v)
			}
			// Replace only the iris texels with their old flat normals. Every
			// other byte, including the eyelids, must match the shipped 0.1 map.
			for row := range 512 {
				for col := range 512 {
					x, y := (float64(col)+.5)/2, (float64(row)+.5)/2
					if math.Hypot(x-tc.x, y-tc.y) >= tc.radius {
						continue
					}
					idx := 18 + 3*(512*row+col)
					if mask[18+3*((row/2)*256+col/2)] != 0 {
						t.Fatalf("hair overlaps iris at %d,%d", col, row)
					}
					if y < 1 && [3]byte(normals[idx:idx+3]) != [3]byte{255, 128, 128} {
						t.Fatalf("texture edge changed at %d,%d", col, row)
					}
					copy(normals[idx:idx+3], []byte{255, 128, 128})
				}
			}
			if got := fmt.Sprintf("%x", sha256.Sum256(normals)); got != tc.previous {
				t.Fatalf("material changed outside iris: %s", got)
			}
		})
	}
}
