package mods

import "math"

const PFHC01ID = "sl-pfhc01"

const pfhc01Manifest = `[mod]
id = "sl-pfhc01"
name = "Spire Light - PFHC01"
version = "0.2.0"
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
	return headMask(pfhc01Hair), headNormals(pfhc01Relief)
}

// AddPFHC01 keeps the five K1 alignment textures and their portraits intact.
// The same head geometry and UVs are used at every stage.
func AddPFHC01(root string) (Entry, error) {
	mask, normals := PFHC01Maps()
	return addHeadMaps(root, "pfhc01", pfhc01Manifest, mask, normals)
}

func pfhc01Hair(x, y float64) float64 {
	outer := headUV{x, y}.box(165, 32, 260, 261, 8)
	edge := headFade((x+.69*y-212)/12) * headFade((y-39)/14)
	lower := headFade((y-201)/12) * headFade((x-86)/12) * headFade((x+.85*y-279)/12)
	return max(outer*edge, lower)
}

func pfhc01Relief(p headUV, u, v float64) (float64, float64) {
	x, y := p.x, p.y
	// Both eye meshes mirror the iris at the low-U edge. The vertical
	// slope is shared across the fold. Feather it before the skin UVs.
	// Keep the lids flat and let the existing lighting supply the glint.
	if x > 159 && x < 173 && y > 10 && y < 35 {
		dx, dy := (x-160.875)/12, (y-22.5)/12
		w := headFade((1-math.Hypot(dx, dy))/.55) * headFade((x-159)/1.5)
		return .89 * dx * w, 2 * dy * w
	}

	cheek := p.oval(55, 125, 34, 32, .57)
	jaw := p.oval(33, 88, 24, 17, .7)
	forehead := p.oval(45, 217, 31, 15, .7)
	skin := max(cheek, jaw, forehead*.8)
	lip := p.oval(11, 104, 10, 9, .65)
	hair := p.box(170, 40, 257, 253, 13) * headFade((x+.65*y-222)/16)
	fringe := p.box(95, 219, 168, 258, 8) * headFade((x+.85*y-297)/8)

	// Fade to a flat tangent normal outside the selected islands.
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
	return nx, ny
}
