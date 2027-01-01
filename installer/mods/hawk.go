package mods

import "math"

const HawkID = "sl-hawk-panels"

const hawkManifest = `[mod]
id = "sl-hawk-panels"
name = "Spire Light - Ebon Hawk Panels"
version = "0.1.0"
game = "k1"
engine_api = "0.4"
tier = 1
redistributable = false
authors = ["Spire Light"]

[capabilities]
assets = true
`

// A panel is a local emission mask in bottom-up 256-unit UV space.
// Leave the display artwork to K1 and the surrounding lightmaps intact.
type panel struct {
	x0, y0, x1, y1   int
	red, green, blue byte
}

func panelGlow(panels ...panel) []byte {
	const n = 256
	tga := make([]byte, 18+3*n*n)
	tga[2], tga[13], tga[15], tga[16] = 2, 1, 1, 24
	for _, p := range panels {
		for y := max(0, p.y0-2); y < min(n, p.y1+2); y++ {
			for x := max(0, p.x0-2); x < min(n, p.x1+2); x++ {
				d := min(x-p.x0, y-p.y0, p.x1-x, p.y1-y)
				t := min(1.0, max(0.0, (float64(d)+1.25)/2.75))
				scale := t * t * (3 - 2*t)
				offset := 18 + (y*n+x)*3
				for j, c := range [3]byte{p.blue, p.green, p.red} {
					tga[offset+j] = byte(math.RoundToEven(float64(c) * scale))
				}
			}
		}
	}
	return tga
}

func AddHawkPanels(root string) (Entry, error) {
	keys := []panel{
		{19, 23, 61, 60, 47, 64, 78}, {208, 29, 245, 61, 47, 64, 78}, {3, 132, 27, 147, 45, 41, 28},
	}
	for _, y := range []int{73, 81, 89} {
		for _, x := range []int{56, 65, 73, 82} {
			keys = append(keys, panel{x, y, x + 5, y + 5, 74, 93, 61})
		}
	}
	for _, y := range []int{219, 226} {
		for _, x := range []int{44, 52, 60, 68, 76, 151, 159, 167, 175} {
			keys = append(keys, panel{x, y, x + 5, y + 5, 72, 92, 62})
		}
	}
	return importLocalFiles(root, []byte(hawkManifest), "Override", map[string][]byte{
		"leh_panel01_e.tga": panelGlow(keys...),
		"leh_scre01_e.tga": panelGlow(
			panel{6, 17, 120, 108, 13, 57, 94}, panel{6, 146, 120, 237, 13, 57, 94},
			panel{134, 17, 248, 108, 13, 57, 94}, panel{134, 146, 248, 237, 13, 57, 94}),
		"leh_scre02_e.tga": panelGlow(
			panel{13, 71, 52, 104, 10, 61, 109}, panel{168, 219, 210, 249, 10, 56, 95},
			panel{93, 230, 138, 248, 11, 58, 87}, panel{27, 163, 47, 186, 25, 24, 76},
			panel{60, 194, 81, 216, 23, 25, 84}, panel{221, 23, 245, 46, 26, 25, 77},
			panel{223, 130, 246, 154, 43, 21, 89}),
		"leh_scre03_e.tga": panelGlow(panel{36, 121, 209, 221, 55, 25, 4}),
	})
}
