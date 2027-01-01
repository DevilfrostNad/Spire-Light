package mods

const TraskHairID = "sl-trask-hair"

const traskHairManifest = `[mod]
id = "sl-trask-hair"
name = "Spire Light - Trask - Hair"
version = "0.1.0"
game = "k1"
engine_api = "0.4"
tier = 1
redistributable = false
authors = ["Spire Light"]

[capabilities]
assets = true
`

func AddTraskHair(root string) (Entry, error) {
	return importLocalPack(root, []byte(traskHairManifest), "Override", "n_traskh_slp.tga", traskHairMask())
}

func traskHairMask() []byte {
	const n = 128
	data := make([]byte, 18+3*n*n)
	data[2], data[12], data[14], data[16] = 2, n, n, 24
	for row := range n {
		y := float64(2*row + 1)
		for col := range n {
			x := float64(2*col + 1)
			// In the stock 256-unit UV layout the crown and temple meet
			// on separate islands. Keep both sides of the seam on skin.
			d := min(
				.49*(y-251+1.78*(x-71.56)),
				.568*(y-216.7+1.44*(x-90.77)),
				y-196,
				.89*(y-196-.49*(x-183)),
				.34*(y-217-2.74*(x-226)),
			)
			// Leave five units clear, then ease into the hair response.
			blue := byte(.5 + 80*headFade((d-5)/16))
			i := 18 + 3*(row*n+col)
			data[i], data[i+2] = blue, 255-blue
		}
	}
	return data
}
