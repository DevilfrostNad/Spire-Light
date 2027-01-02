package mods

import "math"

const PMHB05ID = "sl-pmhb05"

const pmhb05Manifest = `[mod]
id = "sl-pmhb05"
name = "Spire Light - PMHB05"
version = "0.2.0"
game = "k1"
engine_api = "0.4"
tier = 1
redistributable = false
authors = ["Spire Light"]

[capabilities]
assets = true
`

// PMHB05Maps builds only the two material maps. Diffuse textures, the
// portrait and the original eye and lid meshes stay with the game.
func PMHB05Maps() (mask, normals []byte) {
	return headMask(pmhb05Hair), headNormals(pmhb05Relief)
}

func AddPMHB05(root string) (Entry, error) {
	mask, normals := PMHB05Maps()
	return addHeadMaps(root, "pmhb05", pmhb05Manifest, mask, normals)
}

// The short cut sits above the face on one UV island. Taper the edges
// before the temples and sides of the head, which share the same mesh.
func pmhb05Hair(x, y float64) float64 {
	d := min(x+.75*y-257, x+.43*y-188, 2*y-174-x, y-194, 258-y, 254-x)
	return headFade(d / 6)
}

func pmhb05Relief(p headUV, u, v float64) (float64, float64) {
	x, y := p.x, p.y
	// Both axes of this iris are mirrored. Return to a flat normal
	// before the outer edge of the texture to avoid a wrap seam.
	if x > 67 && x < 90 && y > 1 && y < 23 {
		dx, dy := (x-86.35)/19, (y-3.55)/19
		w := headFade((1-math.Hypot(dx, dy))/.55) * headFade((90-x)/3) * headFade((y-1)/2)
		return 1.25 * dx * w, 2.85 * dy * w
	}
	skin := max(p.oval(62, 142, 24, 17, .62), .8*p.oval(45, 225, 26, 14, .68))
	nx, ny := skin*u*.062, skin*v*.062
	if hair := pmhb05Hair(x, y); hair > 0 {
		// Subtle grain along the crop, without deep grooves in the scalp.
		grain := .11 * math.Cos(3.55*x+.68*y+math.Sin(.13*y)*1.8+.65*u)
		nx += hair * (grain + .075*u)
		ny += hair * (.19*grain + .076*v)
	}
	return nx, ny
}
