package characters

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestImportedHeadAnimationOptions(t *testing.T) {
	const speech = "# Spire Light\n[speech]\ncoarticulation = true\n"
	const lids = "# Spire Light\n[eyelids]\ngain = 1.08\nmax_turn = 30.0\n"
	const both = "# Spire Light\n[speech]\ncoarticulation = true\n\n[eyelids]\ngain = 1.08\nmax_turn = 30.0\n"
	const profile = "models/p_carthh.toml"
	input := filepath.Join(t.TempDir(), "carth")
	write(t, filepath.Join(input, "p_carthh.mdl"), model())
	write(t, filepath.Join(input, "p_carthh.mdx"), []byte("mesh"))
	write(t, filepath.Join(input, "p_carthh01.tga"), tga())
	write(t, filepath.Join(input, profile), []byte("[eyelids]\ngain = 2.0\nmax_turn = 60.0\n"))

	for _, tc := range []struct {
		name string
		opts Options
		want string
	}{
		{"off", Options{}, ""},
		{"speech", Options{Speech: true}, speech},
		{"eyelids", Options{Eyelids: true}, lids},
		{"both", Options{Speech: true, Eyelids: true}, both},
		{"legacy", Options{FacialAnimation: true}, both},
		{"legacy-speech", Options{FacialAnimation: true, Speech: true}, both},
		{"legacy-eyelids", Options{FacialAnimation: true, Eyelids: true}, both},
		{"legacy-both", Options{FacialAnimation: true, Speech: true, Eyelids: true}, both},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "pack")
			must(t, BuildWithOptions(map[string]string{"carth": input}, out, tc.opts, nil))
			var m manifest
			must(t, json.Unmarshal(read(t, filepath.Join(out, "spire-manifest.json")), &m))
			if tc.want == "" {
				if _, err := os.Lstat(filepath.Join(out, "models")); !os.IsNotExist(err) {
					t.Fatal("disabled animation produced a models directory")
				}
				for _, row := range m.Files {
					if row.Generated || row.Name == profile {
						t.Fatal("unexpected manifest entry", row)
					}
				}
				return
			}
			if got := string(read(t, filepath.Join(out, profile))); got != tc.want {
				t.Fatalf("unexpected profile %q", got)
			}
			sum := sha256.Sum256([]byte(tc.want))
			want := asset{Name: profile, Source: "carth", Family: "carth_head", Generated: true,
				Size: int64(len(tc.want)), SHA256: hex.EncodeToString(sum[:])}
			var generated []asset
			for _, row := range m.Files {
				if row.Generated {
					generated = append(generated, row)
				}
			}
			if len(generated) != 1 || generated[0] != want {
				t.Fatal("unexpected generated profile metadata", generated)
			}
		})
	}
}

func TestFacialProfilesRequireMatchingPair(t *testing.T) {
	for _, mdx := range []*entry{nil, {source: "party", parent: "a"}, {source: "carth", parent: "b"}} {
		files := entries{
			"p_carthh.mdl": {source: "carth", parent: "a"},
			"p_carthh.mdx": mdx,
		}
		if got := files.facialProfiles(eyelidSettings); len(got) != 0 {
			t.Fatal("generated a profile without a matching mesh", got)
		}
	}
}
