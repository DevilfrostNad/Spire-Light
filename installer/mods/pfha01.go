package mods

import "math"

const PFHA01ID = "sl-pfha01"

const pfha01Manifest = `[mod]
id = "sl-pfha01"
name = "Spire Light - PFHA01"
version = "0.2.0"
game = "k1"
engine_api = "0.4"
tier = 1
redistributable = false
authors = ["Spire Light"]

[capabilities]
assets = true
`

// PFHA01Maps generates the shared mask and normals for the original K1 head.
// Each alignment stage keeps its own diffuse, alpha and inventory portrait.
func PFHA01Maps() (mask, normals []byte) {
	return headMask(pfha01Hair), headNormals(pfha01Relief)
}

func AddPFHA01(root string) (Entry, error) {
	mask, normals := PFHA01Maps()
	return addHeadMaps(root, "pfha01", pfha01Manifest, mask, normals)
}

// The swept hair and the temple share part of the stock UV layout. Keep
// the overlap on the skin preset and widen the mask only above the face.
func pfha01Hair(x, y float64) float64 {
	left := max(102., min(127., 571-2*y))
	d := min(x-left, x+1.15*y-330, y-84, 255-x, 257-y)
	// The fringe overlaps the crown along two edges of the opaque mesh.
	// Ease the fill and relief near this seam. Layered alpha stays original.
	edge := min(187.12+(x-137.41), 215.41+.694*(x-165.6))
	crown := headFade((edge - y - 3) / 19)
	return headFade(d/8) * (.15 + .85*crown)
}

func pfha01Relief(p headUV, u, v float64) (float64, float64) {
	x, y := p.x, p.y
	// The fringe and skin are on separate islands. Both eyes fold along
	// the high-V edge. Keep the vertical slope zero on the fold.
	if x > 134 && x < 156 && y > 125 && y < 146 {
		dx, dy := (x-144.8)/10, (y-135.45)/10
		w := headFade((1 - math.Hypot(dx, dy)) / .55)
		return 1.2 * dx * w, 3 * dy * w
	}
	if hair := pfha01Hair(x, y); hair > 0 {
		// Bend the strands towards the nape. Use the local slope of
		// the same curve to turn the tangent normal with the strands.
		fall := max(0., 195-y)
		lock := x + .25*y - .0035*fall*fall + .002*(x-170)*(y-180)
		slope := (.25 + .007*fall + .002*(x-170)) / (1 + .002*(y-180))
		strand := .108 * math.Cos(2.94*lock+1.9*math.Sin(.086*y)+.55*u)
		grain := .052 * math.Cos(1.32*lock+.7*math.Sin(.14*x+.16*y)+.28*v)
		nx := hair * (strand + grain) / math.Sqrt(1+slope*slope)
		return nx, nx * slope
	}

	cheek := p.oval(61, 139, 27, 21, .63)
	jaw := p.oval(57, 93, 16, 14, .67)
	forehead := p.oval(41, 222, 31, 16, .68)
	skin := max(cheek, .8*jaw, .8*forehead)
	// Leave the opening between the two lips flat as the jaw moves.
	lip := max(p.oval(14, 109, 10, 3.3, .7), p.oval(16, 120, 12, 4, .7))
	nx, ny := skin*u*.062, skin*v*.062
	if lip > 0 {
		nx += lip * (u*.045 + .046*math.Sin(2.9*x))
		ny += lip * v * .047
	}
	return nx, ny
}
