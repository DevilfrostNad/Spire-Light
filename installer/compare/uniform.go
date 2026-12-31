package compare

// Uniform selects a catalog preview. The zero value keeps the character
// comparison independent of the catalog, including user character packs.
type Uniform uint8

const (
	NoUniform Uniform = iota
	MaleUniform
	FemaleUniform
)

func (u Uniform) body() string {
	if u == FemaleUniform {
		return "n_repsold_f"
	}
	return "n_repsold"
}

func (u Uniform) head() string {
	if u == FemaleUniform {
		// A stock K1 head on a staged model, never a player save.
		return "pfha01"
	}
	return "n_traskh"
}

// Select only the author's body pair. The female model also requires
// the matching texture. The male one uses the game's original texture.
func (u Uniform) accepts(name string) bool {
	body := u.body()
	return name == body+".mdl" || name == body+".mdx" ||
		(u == FemaleUniform && (name == "n_repsold_f01.tpc" || name == "n_repsold_f01.tga"))
}
