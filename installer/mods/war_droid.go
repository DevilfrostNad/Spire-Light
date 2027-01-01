package mods

import "math"

const WarDroidID = "sl-war-droid"

const warDroidManifest = `[mod]
id = "sl-war-droid"
name = "Spire Light - War Droid"
version = "0.1.0"
game = "k1"
engine_api = "0.4"
tier = 1
redistributable = false
authors = ["Spire Light"]

[capabilities]
assets = true
`

// AddWarDroid supplies a PBR map for the fourth K1 war droid texture only.
func AddWarDroid(root string) (Entry, error) {
	return importLocalPack(root, []byte(warDroidManifest), "Override", "c_drdwar04_rm.tga", stockMaterialMap(warDroidPixel))
}

// Work in the original 512-unit UV space. Keep the existing painted
// shell distinct from the darker recesses, joints and exposed hardware.
func warDroidPixel(x, y float64) (byte, byte) {
	fade := func(d float64) float64 {
		v := min(1.0, max(0.0, 0.5+d/6))
		return v * v * (3 - 2*v)
	}
	rect := func(a, b, c, d float64) float64 {
		return fade(min(x-a, c-x, y-b, d-y))
	}
	joint := func(a, b, r float64) float64 {
		return fade(r - math.Hypot(x-a, y-b))
	}
	recess := max(rect(0, 0, 119, 99), rect(0, 99, 81, 192), rect(0, 191, 139, 263),
		rect(141, 122, 222, 250), rect(229, 86, 301, 199), rect(215, 122, 284, 228),
		rect(323, 38, 404, 138), rect(394, 40, 512, 120), rect(144, 251, 193, 295),
		rect(272, 350, 333, 422), rect(300, 326, 343, 374), rect(301, 432, 339, 512),
		rect(28, 446, 109, 490), rect(51, 310, 88, 375), rect(376, 332, 481, 386),
		joint(168, 341, 26), joint(162, 427, 22))
	trim := max(rect(41, 210, 93, 255), rect(41, 405, 95, 484), rect(227, 449, 281, 473),
		rect(164, 368, 222, 388), rect(50, 324, 88, 374), rect(443, 269, 491, 290),
		joint(168, 341, 16), joint(162, 427, 13), joint(209, 462, 11))
	rough := (136+58*recess)*(1-trim) + 96*trim
	metal := (78-39*recess)*(1-trim) + 147*trim
	return byte(math.RoundToEven(rough)), byte(math.RoundToEven(metal))
}
