package mods

import (
	"crypto/sha256"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Exercise the same scanner and digest as real archives, with tiny stand-ins.
func cockpitFixture(t *testing.T, variant string) map[string]string {
	t.Helper()
	name := cockpitTitle + variant
	files := map[string]string{"README.txt": "credits", "Override/M12aa_01q.mdl": "model", "Override/M12aa_01q.mdx": "mesh"}
	for _, planet := range []string{"da", "ka", "ko", "ma", "sf", "ta", "un", "ya"} {
		for _, side := range "bflrt" {
			key := fmt.Sprintf("Override/ebo_%s%c.tga", planet, side)
			files[key] = key
		}
	}
	m := legacyManifest(cockpitID, name, "1.0.0", "Sithspecter", "https://deadlystream.com/files/file/938-high-quality-cockpit-skyboxes/")
	r, err := m.open()
	check(t, err)
	b, err := io.ReadAll(r)
	check(t, err)
	check(t, r.Close())
	files["mod.toml"] = string(b)
	old := cockpitSets[variant]
	t.Cleanup(func() { cockpitSets[variant] = old })
	fake := old
	fake.size = 0
	h := sha256.New()
	packed := map[string]string{}
	for _, rel := range slices.Sorted(maps.Keys(files)) {
		body := files[rel]
		fmt.Fprintf(h, "%s\x00%d\x00%s", rel, len(body), body)
		if rel != "mod.toml" {
			fake.size += int64(len(body))
			packed[name+"/"+rel] = body
		}
	}
	fake.digest = fmt.Sprintf("%x", h.Sum(nil))
	cockpitSets[variant] = fake
	return packed
}

func TestCockpitZIP(t *testing.T) {
	for _, v := range []string{"S", "M", "L", "XL"} {
		t.Run(v, func(t *testing.T) {
			root := t.TempDir()
			files := cockpitFixture(t, v)
			original := archive(t, files)
			entry, err := Import(root, original)
			check(t, err)
			if entry != (Entry{cockpitID, cockpitTitle + v, "1.0.0", true}) {
				t.Fatal(entry)
			}
			dir := filepath.Join(root, "User", "Addons", cockpitID)
			data, err := os.ReadFile(filepath.Join(dir, "README.txt"))
			check(t, err)
			if string(data) != "credits" {
				t.Fatal("missing credits")
			}
			for _, on := range []bool{false, true} {
				check(t, SetEnabled(root, cockpitID, on))
				layers, err := Layers(root)
				check(t, err)
				if strings.Contains(layers, cockpitID) != on {
					t.Fatal(layers)
				}
			}
			if v == "S" {
				_, err = Import(root, archive(t, cockpitFixture(t, "M")))
				rejected(t, err)
			}
			write(t, filepath.Join(dir, "Override", "M12aa_01q.mdx"), []byte("Mesh"))
			_, err = Layers(root)
			rejected(t, err)
			_, err = pack(dir, "")
			rejected(t, err)
		})
	}
}

func TestCockpitRejectChanges(t *testing.T) {
	files := cockpitFixture(t, "S")
	base := cockpitTitle + "S/"
	key := base + "Override/ebo_dab.tga"
	for _, change := range []func(map[string]string){
		func(m map[string]string) { delete(m, key) },
		func(m map[string]string) { m[key] = strings.ToUpper(m[key]) },
		func(m map[string]string) { m[base+"README.txt"] = "Credits" },
		func(m map[string]string) { m[base+"Override/M12aa_01q.mdl"] = "Model" },
		func(m map[string]string) { m[base+"Override/ebo_daf.tga"] = m[key] },
		func(m map[string]string) { m[base+"Override/extra.tga"] = m[key]; delete(m, key) },
		func(m map[string]string) { m[cockpitTitle+"L/Override/ebo_dab.tga"] = m[key]; delete(m, key) },
		func(m map[string]string) { m["other/"] = "" },
		func(m map[string]string) { m["mod.toml"] = "[mod]\nid=\"ds-k1-938\"\nname=\"Spoof\"" },
	} {
		root := t.TempDir()
		m := maps.Clone(files)
		change(m)
		_, err := Import(root, archive(t, m))
		rejected(t, err)
		list, err := os.ReadDir(filepath.Join(root, "User", "Addons"))
		check(t, err)
		if len(list) != 0 {
			t.Fatal(list)
		}
	}
}

// Optional local verification of an unmodified author ZIP, never a CI fixture.
func TestOriginalCockpit(t *testing.T) {
	src := os.Getenv("SPIRE_COCKPIT_TEST_ZIP")
	if src == "" {
		t.Skip("requires a local High Quality Cockpit Skyboxes archive")
	}
	root := t.TempDir()
	entry, err := Import(root, src)
	check(t, err)
	if entry.ID != cockpitID || !entry.Enabled {
		t.Fatal(entry)
	}
	layers, err := Layers(root)
	check(t, err)
	if !strings.Contains(layers, cockpitID) {
		t.Fatal(layers)
	}
	check(t, Remove(root, cockpitID))
}
