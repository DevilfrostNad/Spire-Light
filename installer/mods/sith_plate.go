package mods

import "math"

const SithPlateID = "sl-sith-plate"

const sithPlateManifest = `[mod]
id = "sl-sith-plate"
name = "Spire Light - Sith Plate"
version = "0.1.0"
game = "k1"
engine_api = "0.4"
tier = 1
redistributable = false
authors = ["Spire Light"]

[capabilities]
assets = true
`

// AddSithPlate supplies a PBR map for the third stock armour variant only.
func AddSithPlate(root string) (Entry, error) {
	return importLocalPack(root, []byte(sithPlateManifest), "Override", "n_sithsoldier03_rm.tga", stockMaterialMap(sithPlatePixel))
}

// Coordinates use the stock 512-unit UV layout, from the bottom of the TGA.
// Feather material boundaries so lower mip levels keep a soft transition.
func sithPlatePixel(x, y float64) (byte, byte) {
	fade := func(d float64) float64 {
		v := min(1.0, max(0.0, 0.5+d/6))
		return v * v * (3 - 2*v)
	}
	rect := func(a, b, c, d float64) float64 {
		return fade(min(x-a, c-x, y-b, d-y))
	}
	// Body glove, joints and dark recesses below the hard plates.
	cloth := max(rect(262, 0, 512, 151), rect(278, 148, 421, 179), rect(65, 236, 151, 332),
		rect(41, 288, 68, 335), rect(150, 226, 209, 293), rect(231, 302, 391, 384),
		rect(260, 285, 367, 312), rect(457, 286, 512, 321), rect(361, 263, 421, 299))
	shield := rect(120, 226, 207, 288)
	trim := max(rect(189, 19, 244, 71), rect(181, 335, 231, 370), rect(76, 425, 126, 490), rect(273, 470, 349, 492))
	rough := ((126-31*trim)*(1-cloth)+216*cloth)*(1-shield) + 74*shield
	metal := ((87+28*trim)*(1-cloth))*(1-shield) + 32*shield
	return byte(math.RoundToEven(rough)), byte(math.RoundToEven(metal))
}
