package mods

const ForgeID = "sl-forge"

const forgeManifest = `[mod]
id = "sl-forge"
name = "Spire Light - Forge Console"
version = "0.1.0"
game = "k1"
engine_api = "0.4"
tier = 1
redistributable = false
authors = ["Spire Light"]

[capabilities]
assets = true
`

// AddForgeConsole lights the three repeated indicators and three lower
// buttons on the stock K1 console, leaving its white glyphs untouched.
func AddForgeConsole(root string) (Entry, error) {
	glow := panelGlow(
		panel{241, 127, 250, 134, 112, 35, 10},
		panel{241, 194, 250, 200, 120, 44, 12},
		panel{241, 221, 250, 227, 112, 35, 10},
		panel{205, 8, 217, 28, 75, 19, 6},
		panel{221, 8, 231, 28, 75, 19, 6},
		panel{205, 32, 231, 42, 91, 26, 6},
	)
	return importLocalPack(root, []byte(forgeManifest), "Override", "lsf_scre01_e.tga", glow)
}
