package mods

const CarthHairID = "sl-carth-hair"

const carthHairManifest = `[mod]
id = "sl-carth-hair"
name = "Spire Light - Carth - Hair"
version = "0.1.0"
game = "k1"
engine_api = "0.4"
tier = 1
redistributable = false
authors = ["Spire Light"]

[capabilities]
assets = true
`

func AddCarthHair(root string) (Entry, error) {
	return importLocalPack(root, []byte(carthHairManifest), "Override", "p_carthh01_slp.tga", carthHairMask())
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
			edge := max(97-0.8*max(0, v-48), 80.0)
			end := 127.0 - 16*min(1.0, max(0, (v-72)/9))
			d := min(u-edge, end-u)
			t := min(1.0, max(0, d/4))
			blue := byte(88*t*t*(3-2*t) + 0.5)
			i := 18 + (y*n+x)*3
			data[i], data[i+2] = blue, 255-blue
		}
	}
	return data
}
