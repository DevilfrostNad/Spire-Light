package mods

import "math"

const PFHC01ID = "sl-pfhc01"

const pfhc01Manifest = `[mod]
id = "sl-pfhc01"
name = "Spire Light - PFHC01"
version = "0.1.0"
game = "k1"
engine_api = "0.4"
tier = 1
redistributable = false
authors = ["Spire Light"]

[capabilities]
assets = true
`

// PFHC01Maps generates the skin and hair mask and the tangent-space normal map
// as TGA files in memory, without installing the add-on.
func PFHC01Maps() (mask, normals []byte) {
	return pfhc01Mask(), pfhc01Normals()
}

// AddPFHC01 keeps the five K1 alignment textures and their portraits intact.
// The same head geometry and UVs are used at every stage.
func AddPFHC01(root string) (Entry, error) {
	mask, normals := PFHC01Maps()
	files := make(map[string][]byte, 10)
	for _, stage := range []string{"", "d1", "d2", "d3", "d"} {
		base := "pfhc01" + stage
		files[base+"_slp.tga"] = mask
		files[base+"_n.tga"] = normals
	}
	return importLocalFiles(root, []byte(pfhc01Manifest), "Override", files)
}

// Both maps are authored in the stock 256-unit UV space, bottom row first.
type pfhc01UV struct{ x, y float64 }

func pfhc01Fade(t float64) float64 {
	t = min(1.0, max(0.0, t))
	return t * t * (3 - 2*t)
}

func (p pfhc01UV) box(a, b, c, d, w float64) float64 {
	return pfhc01Fade(min(p.x-a, p.y-b, c-p.x, d-p.y) / w)
}

func (p pfhc01UV) oval(x, y, rx, ry, w float64) float64 {
	return pfhc01Fade((1 - math.Hypot((p.x-x)/rx, (p.y-y)/ry)) / w)
}

func pfhc01Mask() []byte {
	const n = 256
	data := make([]byte, 18+3*n*n)
	data[2], data[13], data[15], data[16] = 2, 1, 1, 24
	for row := range n {
		for col := range n {
			x, y := float64(col)+.5, float64(row)+.5
			outer := pfhc01UV{x, y}.box(165, 32, 260, 261, 8)
			edge := pfhc01Fade((x+.69*y-212)/12) * pfhc01Fade((y-39)/14)
			lower := pfhc01Fade((y-201)/12) * pfhc01Fade((x-86)/12) * pfhc01Fade((x+.85*y-279)/12)
			// Blue blends in hair, red retains skin. Eyes have separate meshes.
			blue := byte(math.RoundToEven(216 * max(outer*edge, lower)))
			i := 18 + 3*(row*n+col)
			data[i], data[i+2] = blue, 255-blue
		}
	}
	return data
}

func pfhc01Normals() []byte {
	const n = 512
	data := make([]byte, 18+3*n*n)
	data[2], data[13], data[15], data[16] = 2, 2, 2, 24
	pack := func(v float64) byte { return byte(math.RoundToEven((1 + v) * 127.5)) }
	for row := range n {
		for col := range n {
			x, y := (float64(col)+.5)/2, (float64(row)+.5)/2
			p := pfhc01UV{x, y}
			cheek := p.oval(55, 125, 34, 32, .57)
			jaw := p.oval(33, 88, 24, 17, .7)
			forehead := p.oval(45, 217, 31, 15, .7)
			skin := max(cheek, jaw, forehead*.8)
			lip := p.oval(11, 104, 10, 9, .65)
			hair := p.box(170, 40, 257, 253, 13) * pfhc01Fade((x+.65*y-222)/16)
			fringe := p.box(95, 219, 168, 258, 8) * pfhc01Fade((x+.85*y-297)/8)

			// Fade to a flat tangent normal outside the selected islands.
			u, v := materialNoise(uint32(col), uint32(row)), materialNoise(uint32(row), uint32(col))
			nx, ny := skin*u*.068, skin*v*.068
			if hair > 0 {
				a := .14*math.Cos(x*3.1+y*.45+math.Sin(.08*y)*3+u*.48) + .068*math.Cos(x*1.25+y*.31+1.3*math.Sin(.07*y))
				nx += hair * a
				ny += hair * a * .15
			}
			if fringe > 0 {
				b := .16 * math.Cos(y*3.3-.47*x+2*math.Sin(.09*x)+v*.42)
				nx -= .16 * b * fringe
				ny += b * fringe
			}
			if lip > 0 {
				nx += lip * (u*.04 + .07*math.Sin(3*x))
				ny += lip * v * .06
			}
			z := 1 / math.Sqrt(1+nx*nx+ny*ny)
			i := 18 + 3*(row*n+col)
			data[i], data[i+1], data[i+2] = pack(z), pack(ny*z), pack(nx*z)
		}
	}
	return data
}
