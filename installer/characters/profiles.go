package characters

import (
	"crypto/sha256"
	"encoding/hex"
)

// KJK model_file applies gain to the existing eyelid animation. max_turn is
// an absolute angle in degrees and never shortens a larger authored turn.
// Never load settings from an input archive.
const facialSettings = `# Spire Light
[speech]
coarticulation = true

[eyelids]
gain = 1.08
max_turn = 30.0
`

func (files entries) facialProfiles() []asset {
	sum := sha256.Sum256([]byte(facialSettings))
	var profiles []asset
	for _, stem := range []string{"n_traskh", "p_bastilah", "p_carthh"} {
		mdl, mdx := files[stem+".mdl"], files[stem+".mdx"]
		if mdl == nil || mdx == nil || mdl.source != mdx.source || mdl.parent != mdx.parent {
			continue
		}
		// In the manifest source identifies the owning mesh, generated
		// distinguishes local settings from that author's resources.
		profiles = append(profiles, asset{
			Name: "models/" + stem + ".toml", Source: mdl.source, Family: mdl.family,
			Size: int64(len(facialSettings)), SHA256: hex.EncodeToString(sum[:]), Generated: true,
		})
	}
	return profiles
}
