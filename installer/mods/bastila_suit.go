package mods

import "math"

const BastilaSuitID = "sl-bastila-suit"

const bastilaSuitManifest = `[mod]
id = "sl-bastila-suit"
name = "Spire Light - Bastila Suit"
version = "0.1.0"
game = "k1"
engine_api = "0.4"
tier = 1
redistributable = false
authors = ["Spire Light"]

[capabilities]
assets = true
`

// AddBastilaSuit leaves the K1 model, colour, transparency and head intact.
func AddBastilaSuit(root string) (Entry, error) {
	return importLocalFiles(root, []byte(bastilaSuitManifest), "Override", map[string][]byte{
		"p_bastilabb01_rm.tga": stockMaterialMap(suitFinish),
		"p_bastilabb01_n.tga":  suitNormals(),
	})
}

// Work in the same 512-unit UV space for both maps. Blend boundaries
// instead of outlining islands, especially where the collar is mirrored.
type suitUV struct{ x, y float64 }

func suitFade(t float64) float64 {
	t = min(1., max(0., t))
	return t * t * (3 - 2*t)
}

func (p suitUV) box(a, b, c, d, w float64) float64 {
	return suitFade((min(p.x-a, p.y-b, c-p.x, d-p.y) + w) / (2 * w))
}

func (p suitUV) oval(x, y, rx, ry float64) float64 {
	return suitFade((1.05 - math.Hypot((p.x-x)/rx, (p.y-y)/ry)) * 6)
}

func suitFinish(x, y float64) (byte, byte) {
	p := suitUV{x, y}
	leather := max(p.box(-8, -8, 76, 182, 4), p.box(-8, 264, 111, 520, 4), p.oval(199, 267, 69, 34),
		p.box(253, -6, 286, 136, 4), p.box(438, 267, 508, 428, 4), p.box(257, 364, 402, 443, 4), p.oval(95, 226, 79, 44))
	trim := max(p.box(267, 309, 317, 367, 4), p.box(341, 309, 389, 367, 4), p.box(483, 18, 497, 41, 4),
		p.oval(190, 230, 17, 7), p.box(441, 462, 466, 472, 4))
	hands := p.box(259, 437, 520, 520, 4)
	base := (214-113*leather)*(1-hands) + 169*hands
	return byte(math.RoundToEven(base*(1-trim) + 95*trim)), byte(math.RoundToEven(119 * trim))
}

// Stable spatial jitter keeps the weave from producing regular stripes.
func materialNoise(x, y uint32) float64 {
	h := x*73856093 ^ y*19349663
	h = (h ^ h>>15) * 2246822519
	return float64((h^h>>13)&255)/127.5 - 1
}

func suitNormals() []byte {
	const n = 512
	data := make([]byte, 18+n*n*3)
	data[2], data[13], data[15], data[16] = 2, 2, 2, 24
	pack := func(v float64) byte { return byte(math.RoundToEven(127.5 * (1 + v))) }
	for row := range n {
		for col := range n {
			x, y := float64(col)+.5, float64(row)+.5
			p := suitUV{x, y}
			weave := max(p.box(87, 8, 232, 149, 10), p.box(304, 8, 460, 230, 11), p.box(135, 326, 247, 496, 11))
			grain := max(p.box(5, 16, 63, 131, 12), p.box(6, 270, 60, 471, 12), p.box(273, 382, 389, 432, 9), p.oval(195, 270, 58, 27))
			u, v := materialNoise(uint32(col), uint32(row)), materialNoise(uint32(row), uint32(col))
			warp := .060 * weave * math.Sin((x+y)*math.Pi/2+.63*math.Sin(y*.18)+.78*u)
			weft := .045 * weave * math.Sin((x-y)*2*math.Pi/5+.9*v)
			nx, ny := warp+weft+.118*grain*u, warp-weft+.118*grain*v
			scale := 1 / math.Sqrt(1+nx*nx+ny*ny)
			i := 18 + (row*n+col)*3
			data[i], data[i+1], data[i+2] = pack(scale), pack(ny*scale), pack(nx*scale)
		}
	}
	return data
}
