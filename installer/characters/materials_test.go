package characters

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func syntheticDXT(blockSize int) []byte {
	// Three levels: 4x4, 2x2 and 1x1.
	data := make([]byte, 128+3*blockSize)
	data[0], data[8], data[10], data[12], data[13] = byte(blockSize), 4, 4, byte(blockSize/4), 3
	return data
}

func TestMaterialMaps(t *testing.T) {
	root := t.TempDir()
	in := filepath.Join(root, "pack.zip")
	out := filepath.Join(root, "out")
	grey := tpc()[:129]
	grey[12] = 1
	resources := map[string][]byte{
		"N_REPSOLD_FH01.TPC":    syntheticDXT(8),
		"N_REPSOLD_FH01_RM.TPC": syntheticDXT(16),
		"N_REPSOLD_FH01_RM.TXI": []byte("mipmap 1"),
		"N_REPSOLD_FH01_N.TGA":  tga(),
		"N_REPSOLD_FH01_H.TPC":  grey,
		"N_REPSOLD_FH01_E.TGA":  tga(),
		"PMHA01D2.TGA":          tga(),
		"PMHA01D2_N.TPC":        syntheticDXT(8),
		"PMHA01D2_RM.TGA":       tga(),
		"PMHA01D2B.TGA":         tga(),
		"PMHA01D2N.TGA":         tga(),
		"PMHA01D2_BUMP.TPC":     tpc(),
		"PMHA01D2BUMP.TPC":      tpc(),
	}
	archive(t, in, resources)
	must(t, BuildWithOptions(map[string]string{"redrob": in}, out, Options{FacialAnimation: true}, nil))
	var m manifest
	must(t, json.Unmarshal(read(t, filepath.Join(out, "spire-manifest.json")), &m))
	if len(m.Files) != len(resources) {
		t.Fatal(m.Files)
	}
	for _, row := range m.Files {
		want := resources[strings.ToUpper(row.Name)]
		body := read(t, filepath.Join(out, "Override", row.Name))
		sum := sha256.Sum256(want)
		if row.Generated || !bytes.Equal(body, want) || row.SHA256 != hex.EncodeToString(sum[:]) || row.Size != int64(len(want)) {
			t.Fatal(row)
		}
	}
	if _, err := os.Lstat(filepath.Join(out, "models")); !os.IsNotExist(err) {
		t.Fatal("texture-only pack created profiles")
	}
	for _, name := range []string{"pmha01_n_h.tga", "p_bastilah04_rm.mdl", "pmha01d4_rm.txi", "pmha01_bump_rm.tpc", "pmha01.kjk_rm.tga", "p_carthh01_rm.tga.exe"} {
		if classify("redrob", "", name) != "" {
			t.Fatal(name)
		}
	}
}

func TestInvalidMaterialMaps(t *testing.T) {
	grey := tga()[:19]
	grey[2], grey[16] = 3, 8
	wide := append(tga(), 0, 0, 0)
	wide[12] = 2
	cube := make([]byte, 128+6*4)
	copy(cube, tpc())
	cube[10] = 6
	for _, tc := range []struct {
		label, want string
		files       map[string][]byte
	}{
		{"missing", "базовая", map[string][]byte{"pmha01_rm.tpc": tpc()}},
		{"different stage", "базовая", map[string][]byte{"pmha01d2.tpc": tpc(), "pmha01d1_n.tga": tga()}},
		{"different model", "базовая", map[string][]byte{"p_carthbb01.tpc": tpc(), "p_carthh01_e.tga": tga()}},
		{"different folder", "базовая", map[string][]byte{"a/pmha01.tpc": tpc(), "b/pmha01_h.tga": tga()}},
		{"other mesh variant", "разных папках", map[string][]byte{"a/pmha01.mdl": model(), "a/pmha01.mdx": []byte("mesh"), "b/pmha01d2.tpc": tpc(), "b/pmha01d2_h.tga": tga()}},
		{"other txi variant", "TXI", map[string][]byte{"a/pmha01.tpc": tpc(), "a/pmha01_h.tga": tga(), "b/pmha01_h.txi": []byte("mipmap 1")}},
		{"two formats", "TGA", map[string][]byte{"pmha01.tpc": tpc(), "pmha01_e.tga": tga(), "pmha01_e.tpc": tpc()}},
		{"missing mip", "повреждён", map[string][]byte{"pmha01.tpc": tpc(), "pmha01_n.tpc": syntheticDXT(16)[:175]}},
		{"aspect ratio", "Пропорции", map[string][]byte{"pmha01.tpc": tpc(), "pmha01_rm.tga": wide}},
		{"grey normal", "цветовые", map[string][]byte{"pmha01.tpc": tpc(), "pmha01_n.tga": grey}},
		{"grey rm", "цветовые", map[string][]byte{"pmha01.tpc": tpc(), "pmha01_rm.tga": grey}},
		{"cube", "двумерные", map[string][]byte{"pmha01.tpc": tpc(), "pmha01_e.tpc": cube}},
	} {
		t.Run(tc.label, func(t *testing.T) {
			root := t.TempDir()
			in := filepath.Join(root, "input.zip")
			archive(t, in, tc.files)
			reject(t, map[string]string{"redrob": in}, filepath.Join(root, "out"), tc.want)
		})
	}
}

func TestProfilesAndSourcePriority(t *testing.T) {
	root := t.TempDir()
	out := filepath.Join(root, "out")
	in := map[string]string{}
	for key, stems := range map[string][]string{"carth": {"p_carthh"}, "trask": {"n_traskh"}, "party": {"p_carthh", "p_bastilah", "p_bastilabb"}, "redrob": {"pmha01"}} {
		dir := filepath.Join(root, key)
		in[key] = dir
		for _, stem := range stems {
			write(t, filepath.Join(dir, stem+".mdl"), model())
			write(t, filepath.Join(dir, stem+".mdx"), []byte("head"))
			write(t, filepath.Join(dir, "models", stem+".toml"), []byte("untrusted"))
		}
	}
	write(t, filepath.Join(in["carth"], "p_carthh01.tga"), tga())
	write(t, filepath.Join(in["party"], "p_carthh01.tpc"), tpc())
	write(t, filepath.Join(in["party"], "p_carthh01_rm.tpc"), tpc())
	write(t, filepath.Join(in["party"], "p_bastilah04.tga"), tga())
	write(t, filepath.Join(in["party"], "p_bastilah04_n.tpc"), syntheticDXT(16))
	must(t, Build(in, out, nil))
	if _, err := os.Lstat(filepath.Join(out, "models")); !os.IsNotExist(err) {
		t.Fatal("default changed")
	}
	out += "2"
	must(t, BuildWithOptions(in, out, Options{FacialAnimation: true}, nil))
	want := map[string]string{"models/n_traskh.toml": "trask", "models/p_carthh.toml": "carth", "models/p_bastilah.toml": "party"}
	entries, err := os.ReadDir(filepath.Join(out, "models"))
	must(t, err)
	if len(entries) != len(want) {
		t.Fatal(entries)
	}
	var m manifest
	must(t, json.Unmarshal(read(t, filepath.Join(out, "spire-manifest.json")), &m))
	expected := []byte("# Spire Light\n[speech]\ncoarticulation = true\n\n[eyelids]\ngain = 1.08\nmax_turn = 30.0\n")
	sum := sha256.Sum256(expected)
	for _, row := range m.Files {
		if row.Name == "p_carthh01_rm.tpc" {
			t.Fatal("wrong provider")
		}
		if !row.Generated {
			continue
		}
		if want[row.Name] != row.Source || !bytes.Equal(read(t, filepath.Join(out, row.Name)), expected) || row.SHA256 != hex.EncodeToString(sum[:]) || row.Size != int64(len(expected)) {
			t.Fatal(row)
		}
		delete(want, row.Name)
	}
	if len(want) != 0 {
		t.Fatal(want)
	}
	must(t, os.Remove(filepath.Join(in["carth"], "p_carthh01.tga")))
	write(t, filepath.Join(in["carth"], "p_carthh01_n.tga"), tga())
	reject(t, in, out+"3", "базовая")
}
