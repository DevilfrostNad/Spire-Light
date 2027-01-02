package characters

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

var citizenFamilies = []struct {
	family, model string
	textures      []string
	head          bool
}{
	{"bith", "n_bith", []string{"n_bith01"}, false},
	{"selkath", "n_selkath", []string{"n_selkath01", "n_selkath01b", "n_selkath02", "n_selkath03"}, false},
	{"dustil_head", "n_dustilh", []string{"n_dustilh01"}, true},
	{"yuthura_head", "n_uthurah", []string{"n_uthurah"}, true},
}

func TestCitizenImport(t *testing.T) {
	root := t.TempDir()
	src, out := filepath.Join(root, "redrob.zip"), filepath.Join(root, "pack")
	const prefix = "KOTOR I/Override/"
	files := map[string][]byte{
		"KOTOR II/Override/N_Bith.mdl": []byte("K2"),
		"TSL/Override/N_Selkath01.tpc": []byte("TSL"),
		"Backup/N_UthuraH.mdx":         []byte("backup"),
		prefix + "N_DustilH_low.mdl":   []byte("low"),
		prefix + "N_Selkath01CR.tpc":   []byte("CR"),
	}
	expected := map[string]string{}
	for _, row := range citizenFamilies {
		add := func(name string, data []byte) {
			files[prefix+strings.ToUpper(name)] = data
			expected[name] = row.family
		}
		add(row.model+".mdl", model())
		add(row.model+".mdx", []byte("mesh"))
		for i, stem := range row.textures {
			if i%2 == 0 {
				add(stem+".tpc", tpc())
			} else {
				add(stem+".tga", tga())
			}
			add(stem+".txi", []byte("mipmap 1"))
		}
	}
	archive(t, src, files)
	must(t, BuildWithOptions(map[string]string{"citizens": src}, out, Options{FacialAnimation: true}, nil))
	var m manifest
	must(t, json.Unmarshal(read(t, filepath.Join(out, "spire-manifest.json")), &m))
	if len(m.Decisions) != len(citizenFamilies) || len(m.Files) != len(expected) {
		t.Fatal(m.Decisions, len(m.Files))
	}
	for i, d := range m.Decisions {
		if d.Family != citizenFamilies[i].family || d.Winner != "citizens" || len(d.Excluded) != 0 {
			t.Fatal(d)
		}
	}
	for _, file := range m.Files {
		if file.Source != "citizens" || file.Generated || file.Family == "" || expected[file.Name] != file.Family {
			t.Fatal(file)
		}
		if !bytes.Equal(read(t, filepath.Join(out, "Override", file.Name)), files[prefix+strings.ToUpper(file.Name)]) {
			t.Error("changed asset", file.Name)
		}
		delete(expected, file.Name)
	}
	if len(expected) != 0 {
		t.Fatal("missing assets", expected)
	}
}

func TestCitizenIndependentSelection(t *testing.T) {
	root := t.TempDir()
	shared := filepath.Join(root, "upscale.zip")
	names := map[string]string{
		"redrob": "p_carthh01.tga", "citizens": "n_selkath01.tga", "gear": "w_blstrrfl_001.tga",
	}
	files := map[string][]byte{}
	separate := map[string]string{}
	for key, name := range names {
		files[name] = tga()
		separate[key] = filepath.Join(root, key)
		for owner, candidate := range names {
			data := []byte("wrong folder")
			if owner == key {
				data = files[name]
			}
			write(t, filepath.Join(separate[key], candidate), data)
		}
	}
	archive(t, shared, files)
	check := func(label string, inputs map[string]string) manifest {
		t.Helper()
		out := filepath.Join(root, label)
		must(t, Build(inputs, out, nil))
		var m manifest
		must(t, json.Unmarshal(read(t, filepath.Join(out, "spire-manifest.json")), &m))
		if len(m.Files) != len(inputs) || len(m.Sources) != len(inputs) {
			t.Fatal(label, m.Files, m.Sources)
		}
		for _, file := range m.Files {
			if inputs[file.Source] == "" || file.Name != names[file.Source] || m.Sources[file.Source] == nil {
				t.Fatal(label, file)
			}
		}
		return m
	}
	for key := range names {
		check("only-"+key, map[string]string{key: shared})
	}
	check("individual-folders", separate)
	m := check("shared-zip", map[string]string{"redrob": shared, "citizens": shared, "gear": shared})
	if m.Sources["citizens"]["label"] != "Жители планет" || m.Sources["redrob"]["label"] != "Герой и экипаж" {
		t.Fatal(m.Sources)
	}
	for _, field := range []string{"author", "name", "url", "version"} {
		if value := m.Sources["citizens"][field]; value == "" || value != m.Sources["redrob"][field] {
			t.Error(field, m.Sources)
		}
	}
}

func TestCitizenResourceScope(t *testing.T) {
	for _, row := range citizenFamilies {
		names := []string{row.model + ".mdl", row.model + ".mdx"}
		for _, stem := range row.textures {
			names = append(names, stem+".tga", stem+".tpc", stem+".txi")
		}
		for _, name := range names {
			if HeadModel(strings.ToUpper(name)) != (row.head && name == row.model+".mdl") {
				t.Error("wrong standalone head selection", name)
			}
			for _, source := range Sources {
				want := ""
				if source.Key == "citizens" {
					want = row.family
				}
				if got := classify(source.Key, "override", name); got != want {
					t.Errorf("%s %s: got %q, want %q", source.Key, name, got, want)
				}
			}
		}
	}
	for _, name := range []string{
		"n_bith01.mdl", "n_bith_low.mdx", "n_bith.tga", "n_bith02.tpc", "n_bith01_n.tga",
		"n_selkath01.mdx", "n_selkath.tpc", "n_selkath01cr.tpc", "n_selkath02b.txi", "n_selkath04.tga", "n_selkath01_b.tga",
		"n_dustilh_low.mdl", "n_dustilh.txi", "n_dustilh01_slp.tga", "n_dustilh02.tpc",
		"n_uthurahcr.mdl", "n_uthurah01.tpc", "n_uthurah_rm.tpc", "n_uthurah_slp.tga", "n_yuthurah.mdl",
	} {
		if classify("citizens", "override", name) != "" || HeadModel(name) {
			t.Error("unsupported variant", name)
		}
	}
}

func TestCitizenRejectsBrokenFamilies(t *testing.T) {
	k2 := model()
	binary.LittleEndian.PutUint32(k2[12:], 4285200)
	wide := append(tga(), 0, 0, 0)
	wide[12] = 2
	for _, tc := range []struct {
		label, reason string
		files         map[string][]byte
	}{
		{"split pair", "MDX", map[string][]byte{"a/n_bith.mdl": model(), "b/n_bith.mdx": []byte("mesh")}},
		{"wrong game", "KOTOR II", map[string][]byte{"n_dustilh.mdl": k2, "n_dustilh.mdx": []byte("mesh")}},
		{"orphan TXI", "TXI", map[string][]byte{"n_uthurah.txi": []byte("mipmap 1")}},
		{"missing diffuse", "n_selkath01.tga", map[string][]byte{"n_selkath01b.tpc": tpc(), "n_selkath02.tga": tga()}},
		{"split textures", "n_selkath01.tga", map[string][]byte{"a/n_selkath01b.tga": tga(), "b/n_selkath01.tpc": tpc()}},
		{"split model", "модель", map[string][]byte{"a/n_selkath01b.tga": tga(), "a/n_selkath01.tpc": tpc(),
			"b/n_selkath.mdl": model(), "b/n_selkath.mdx": []byte("mesh")}},
		{"aspect ratio", "Пропорции", map[string][]byte{"n_selkath01b.tga": wide, "n_selkath01.tpc": tpc()}},
	} {
		t.Run(tc.label, func(t *testing.T) {
			root := t.TempDir()
			src := filepath.Join(root, "redrob")
			for name, data := range tc.files {
				write(t, filepath.Join(src, name), data)
			}
			reject(t, map[string]string{"citizens": src}, filepath.Join(root, "out"), tc.reason)
		})
	}
}
