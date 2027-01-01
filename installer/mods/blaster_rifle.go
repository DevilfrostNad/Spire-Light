package mods

import "math"

const BlasterRifleID = "sl-blaster-rifle"

const blasterRifleManifest = `[mod]
id = "sl-blaster-rifle"
name = "Spire Light - Blaster Rifle"
version = "0.1.0"
game = "k1"
engine_api = "0.4"
tier = 1
redistributable = false
authors = ["Spire Light"]

[capabilities]
assets = true
`

// AddBlasterRifle leaves the K1 rifle model, diffuse and environment map intact.
func AddBlasterRifle(root string) (Entry, error) {
	return importLocalFiles(root, []byte(blasterRifleManifest), "Override", map[string][]byte{
		"w_blstrrfl_001_rm.tga": stockMaterialMap(blasterRiflePixel),
		"w_blstrrfl_001_n.tga":  blasterRifleNormals(),
	})
}

// Both maps use the rifle's original 64-unit UV layout.
type rifleUV struct{ x, y float64 }

func rifleFade(v float64) float64 {
	v = min(1.0, max(0.0, v))
	return v * v * (3 - 2*v)
}

func (p rifleUV) box(x0, y0, x1, y1, w float64) float64 {
	d := min(p.x-x0, p.y-y0, x1-p.x, y1-p.y)
	return rifleFade((d + w) / (2 * w))
}

func blasterRiflePixel(x, y float64) (byte, byte) {
	p := rifleUV{x / 8, y / 8}
	box := func(x0, y0, x1, y1 float64) float64 {
		return p.box(x0, y0, x1, y1, .875)
	}
	grip := box(44, 0, 56.5, 12.75)
	barrel := max(box(25, 37, 60, 46), box(58, 18, 64, 36), box(-1, 60, 65, 66))
	block := box(0, 2, 42, 13)
	rough := 145 + 70*grip - 37*barrel + 21*block
	metal := 95 - 95*grip + 60*barrel - 44*block
	return byte(math.RoundToEven(rough)), byte(math.RoundToEven(metal))
}

func (p rifleUV) height() float64 {
	bolt := func(x, y float64) float64 {
		r := math.Hypot(p.x-x, p.y-y)
		return .13*rifleFade((.96-r)/.41) - .07*rifleFade((.51-r)/.31)
	}
	t := .13*p.box(45, .4, 55.7, 12.2, .42) - .07*p.box(46.3, 1, 55, 11.6, .28)
	if grip := p.box(47, 1.3, 54.3, 11, .28); grip > 0 {
		// The double-angle form keeps the nearly flat rib crests on the
		// same side of the 127.5 rounding boundary as the tested map.
		c := math.Cos(p.y * math.Pi * .8)
		t += .055 * (2*c*c - 1) * grip
	}
	t += .11*p.box(1.3, 2.7, 41.5, 12.6, .47) - .1*p.box(4, 4, 36, 11.3, .55)
	t += .11 * p.box(1.2, 15.7, 55.8, 34.3, .44)
	t += .115*p.box(2.1, 17, 29.3, 27.8, .4) + .09*p.box(30.3, 17, 52.7, 26.8, .4)
	t -= .10 * p.box(31.3, 18.3, 51.7, 25.9, .45)
	t -= .13 * p.box(4.5, 29.5, 50, 32.4, .48)
	for i := range 7 {
		a, b := 2.35*float64(i), 2.6*float64(i)
		t -= .135 * p.box(6+a, 18.2, 7+a, 25.6, .41)
		t -= .115 * p.box(29+b, 38, 30.2+b, 44.7, .42)
	}
	t += .094*p.box(25.2, 37.4, 59.7, 45.7, .31) + .145*p.box(52.4, 37.4, 56.9, 45.7, .47)
	t += .12 * p.box(-3, 60.9, 68, 63.4, .48)
	return t + bolt(3.9, 19.5) + bolt(26.9, 25.6) + bolt(54.1, 32) + bolt(38.1, 6.8) + bolt(58.4, 40.5)
}

func blasterRifleNormals() []byte {
	const n = 256
	data := make([]byte, 18+3*n*n)
	data[2], data[13], data[15], data[16] = 2, 1, 1, 24
	pack := func(v float64) byte { return byte(math.RoundToEven((1 + v) * 127.5)) }

	// Each edge midpoint is shared by adjacent texels. Keep the last
	// vertical sample for each column and the last horizontal one in-row.
	var below [n]float64
	for col := range n {
		below[col] = rifleUV{(float64(col) + .5) / 4, 0}.height()
	}
	for row := range n {
		y := (float64(row) + .5) / 4
		left := rifleUV{0, y}.height()
		for col := range n {
			x := (float64(col) + .5) / 4
			right := rifleUV{x + .125, y}.height()
			above := rifleUV{x, y + .125}.height()
			nx, ny := (left-right)*4, (below[col]-above)*4
			left, below[col] = right, above
			z := 1 / math.Sqrt(1+nx*nx+ny*ny)
			i := 18 + 3*(row*n+col)
			data[i], data[i+1], data[i+2] = pack(z), pack(ny*z), pack(nx*z)
		}
	}
	return data
}
