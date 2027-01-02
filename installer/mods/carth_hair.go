package mods

import "math"

const CarthHairID = "sl-carth-hair"

const carthHairManifest = `[mod]
id = "sl-carth-hair"
name = "Spire Light - Carth - Hair"
version = "0.2.0"
game = "k1"
engine_api = "0.4"
tier = 1
redistributable = false
authors = ["Spire Light"]

[capabilities]
assets = true
`

// CarthHairMaps generates the same two maps for the local add-on and the
// isolated comparison. The game's original diffuse texture stays in place.
func CarthHairMaps() (mask, normals []byte) {
	return carthHairMask(), headNormals(carthHairRelief)
}

func AddCarthHair(root string) (Entry, error) {
	mask, normals := CarthHairMaps()
	return importLocalFiles(root, []byte(carthHairManifest), "Override", map[string][]byte{
		"p_carthh01_slp.tga": mask,
		"p_carthh01_n.tga":   normals,
	})
}

// The stock K1 head uses a shared texture for the scalp and face.
// A broad, feathered patch only over the hair UV island. TGA is BGR,
// bottom row first. Red preserves skin. Limit the blue share to soften highlights.
func carthHairMask() []byte {
	const n = 128
	data := make([]byte, 18+3*n*n)
	data[2], data[12], data[14], data[16] = 2, n, n, 24
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			u, v := float64(x)+0.5, float64(y)+0.5
			d := carthHairEdge(u, v)
			t := min(1.0, max(0, d/4))
			blue := byte(88*t*t*(3-2*t) + 0.5)
			i := 18 + (y*n+x)*3
			data[i], data[i+2] = blue, 255-blue
		}
	}
	return data
}

func carthHairEdge(u, v float64) float64 {
	edge := max(97-0.8*max(0, v-48), 80.0)
	end := 127.0 - 16*min(1.0, max(0, (v-72)/9))
	return min(u-edge, end-u)
}

// The diffuse and mask are shared with the face. Keep the normals flat
// outside the full-strength part of the mask, also at both wrap seams.
// Use a smooth bend for the broad locks and finer, less regular strands
// running in the same direction. Do not recolour the original hair.
func carthHairRelief(p headUV, u, v float64) (float64, float64) {
	x, y := p.x/2, p.y/2
	// The right edge bends sharply below the part. Check the centre of
	// the coarser mask texel as well as the normal sample.
	if carthHairEdge(math.Floor(x)+.5, math.Floor(y)+.5) < 4 {
		return 0, 0
	}
	w := headFade((carthHairEdge(x, y)-4.5)/4) * headFade((min(y, 128-y)-1)/5)
	if w == 0 {
		return 0, 0
	}
	t := .09*y + .05*x
	strand := x + .24*y + 2.4*math.Sin(t) + .43*math.Sin(.33*y+.16*x)
	flow := .29*math.Cos(2.6*strand) + .165*math.Cos(6.7*strand+.55*u)
	return w * (flow + .045*u), w * ((.24+.216*math.Cos(t))*flow + .045*v)
}
