package mods

import "math"

const RepublicTrimID = "sl-republic-trim"

const republicTrimManifest = `[mod]
id = "sl-republic-trim"
name = "Spire Light - Republic Trim"
version = "0.1.0"
game = "k1"
engine_api = "0.4"
tier = 1
redistributable = false
authors = ["Spire Light"]

[capabilities]
assets = true
`

// AddRepublicTrim keeps the stock K1 uniform and supplies only its PBR map.
func AddRepublicTrim(root string) (Entry, error) {
	return importLocalPack(root, []byte(republicTrimManifest), "Override", "n_repsold01_rm.tga", republicTrimMap())
}

// Sample the original 512-unit UV layout at the centres of 256x256 texels.
// TGA stores BGR, bottom row first. Blue leaves the cavity channel fully open.
func republicTrimMap() []byte {
	const n = 256
	data := make([]byte, 18+3*n*n)
	data[2], data[13], data[15], data[16] = 2, 1, 1, 24
	for row := 0; row < n; row++ {
		for col := 0; col < n; col++ {
			roughness, metalness := republicTrimPixel(float64(2*col+1), float64(2*row+1))
			i := 18 + (row*n+col)*3
			data[i], data[i+1], data[i+2] = 255, metalness, roughness
		}
	}
	return data
}

func republicTrimPixel(x, y float64) (byte, byte) {
	soft := func(v float64) float64 {
		v = min(1.0, max(0.0, v))
		return v * v * (3 - 2*v)
	}
	rect := func(x0, y0, x1, y1 float64) float64 {
		return soft((min(x-x0, y-y0, x1-x, y1-y) + 1.5) / 3)
	}
	distance := func(a, b, c, d float64) float64 {
		p, q := c-a, d-b
		t := min(1.0, max(0.0, ((x-a)*p+(y-b)*q)/(p*p+q*q)))
		return math.Hypot(x-a-p*t, y-b-q*t)
	}

	band := soft((8 - min(
		distance(61, 261, 74, 197),
		distance(74, 197, 126, 201),
		distance(126, 201, 146, 257),
	)) / 4)
	metal := max(band, rect(172, 291, 192, 300), rect(307, 24, 312, 43),
		rect(366, 26, 392, 42), rect(419, 27, 467, 41),
		rect(318, 317, 361, 326), rect(405, 446, 418, 458))
	cuff := max(rect(430, 360, 502, 486), rect(407, 415, 497, 471))
	leather := max(rect(272, 25, 467, 42), rect(295, 312, 374, 335), cuff, rect(4, 378, 131, 493))
	// The metal fittings take precedence where the leather regions overlap.
	r := math.RoundToEven((227-83*leather)*(1-metal) + 97*metal)
	g := math.RoundToEven(135 * metal)
	return byte(r), byte(g)
}
