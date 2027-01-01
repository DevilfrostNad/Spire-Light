package characters

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

var crewModels = []struct{ stem, family string }{
	{"p_candh", "cand_head"}, {"p_candbb", "cand_suit"},
	{"p_joleeh", "jolee_head"}, {"p_joleebb", "jolee_suit"},
	{"p_juhanih", "juhani_head"}, {"p_juhanibb", "juhani_suit"},
	{"p_missionh", "mission_head"}, {"p_missionbb", "mission_suit"},
}

func TestCrewRedrobImport(t *testing.T) {
	root := t.TempDir()
	src, out := filepath.Join(root, "crew.zip"), filepath.Join(root, "pack")
	const prefix = "KOTOR I/Override/"
	files := map[string][]byte{
		"KOTOR II/Override/P_CandH.MDL":       []byte("wrong game"),
		"TSL/Override/p_missionbb01.tga":      []byte("wrong game"),
		"Backup 2025/P_JuhaniH01.TXI":         []byte("backup"),
		"Reference Normals/P_JoleeBB01_n.tpc": []byte("reference"),
	}
	expected := map[string]string{}
	for _, row := range crewModels {
		for suffix, data := range map[string][]byte{
			".mdl": model(), ".mdx": []byte("mesh"), "01.tga": tga(),
			"01.txi": []byte("mipmap 1"), "01_n.tpc": tpc(),
		} {
			name := row.stem + suffix
			files[prefix+strings.ToUpper(name)] = data
			expected[name] = row.family
		}
	}
	archive(t, src, files)
	must(t, BuildWithOptions(map[string]string{"redrob": src}, out, Options{FacialAnimation: true}, nil))
	var m manifest
	must(t, json.Unmarshal(read(t, filepath.Join(out, "spire-manifest.json")), &m))
	if len(m.Decisions) != len(crewModels) || len(m.Files) != len(expected) || m.Sources["redrob"]["version"] != "0.52.0" {
		t.Fatal(m.Decisions, len(m.Files), m.Sources)
	}
	for i, d := range m.Decisions {
		if d.Family != crewModels[i].family || d.Winner != "redrob" || len(d.Excluded) != 0 {
			t.Fatal(d)
		}
	}
	for _, file := range m.Files {
		if file.Source != "redrob" || file.Generated || expected[file.Name] != file.Family || file.Family == "" {
			t.Fatal(file)
		}
		if !bytes.Equal(read(t, filepath.Join(out, "Override", file.Name)), files[prefix+strings.ToUpper(file.Name)]) {
			t.Fatal("changed crew asset", file.Name)
		}
		delete(expected, file.Name)
	}
	if len(expected) != 0 {
		t.Fatal("missing crew assets", expected)
	}
}

func TestCrewResourceScope(t *testing.T) {
	for _, row := range crewModels {
		mdl := row.stem + ".mdl"
		if HeadModel(strings.ToUpper(mdl)) != strings.HasSuffix(row.family, "_head") ||
			HeadModel(row.stem+".mdx") || HeadModel(row.stem+"01.tga") || HeadModel("Override/"+mdl) {
			t.Error("wrong standalone head selection", row.stem)
		}
		for _, name := range []string{mdl, row.stem + ".tpc", row.stem + "02_rm.tga"} {
			for _, source := range Sources {
				want := ""
				if source.Key == "redrob" {
					want = row.family
				}
				if got := classify(source.Key, "override", name); got != want {
					t.Errorf("%s %s: got %q, want %q", source.Key, name, got, want)
				}
			}
		}
	}
	for _, name := range []string{"p_candba.mdl", "p_joleeba01.tga", "p_juhaniba.mdx", "p_missionba.tpc",
		"p_candh01.mdl", "p_missionh01_slp.tga", "p_joleeh.toml", "po_juhani.tga", "p_hk47.mdl"} {
		if classify("redrob", "override", name) != "" || HeadModel(name) {
			t.Error("unrelated resource", name)
		}
	}
}

func TestCrewImportRejectsBrokenFamilies(t *testing.T) {
	k2 := model()
	binary.LittleEndian.PutUint32(k2[12:], 4285200)
	for _, tc := range []struct {
		label, reason string
		files         map[string][]byte
	}{
		{"split pair", "MDX", map[string][]byte{"a/p_candh.mdl": model(), "b/p_candh.mdx": []byte("mesh")}},
		{"wrong game", "KOTOR II", map[string][]byte{"p_joleebb.mdl": k2, "p_joleebb.mdx": []byte("mesh")}},
		{"unpaired TXI", "TXI", map[string][]byte{"p_juhanih01.txi": []byte("mipmap 1"), "p_juhanibb01.tga": tga()}},
		{"wrong variant", "текстура", map[string][]byte{"p_missionbb02_n.tpc": tpc(), "p_missionbb01.tga": tga()}},
	} {
		t.Run(tc.label, func(t *testing.T) {
			root := t.TempDir()
			src := filepath.Join(root, "crew")
			for name, data := range tc.files {
				write(t, filepath.Join(src, name), data)
			}
			reject(t, map[string]string{"redrob": src}, filepath.Join(root, "out"), tc.reason)
		})
	}
}
