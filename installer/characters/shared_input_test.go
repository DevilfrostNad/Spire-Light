package characters

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSharedInputPass(t *testing.T) {
	root := t.TempDir()
	dir, zip := filepath.Join(root, "pack"), filepath.Join(root, "pack.zip")
	files := map[string][]byte{
		"TSLPatcher/PMHA01.tga":          tga(), // Allowed for redrob, excluded for gear.
		"TSLPatcher/w_blstrrfl_001.tga":  []byte("ignore"),
		"K1/Override/W_BlstrRfl_001.tga": tga(),
		"K1/Override/N_Selkath01.tpc":    tpc(),
		"KOTOR II/N_Selkath01.tpc":       []byte("ignore"),
		"K1/P_CarthH01.tpc":              tpc(),
	}
	archive(t, zip, files)
	for name, data := range files {
		write(t, filepath.Join(dir, name), data)
	}
	carth := filepath.Join(root, "carth")
	write(t, filepath.Join(carth, "p_carthh.mdl"), model())
	write(t, filepath.Join(carth, "p_carthh.mdx"), []byte("mesh"))
	write(t, filepath.Join(carth, "p_carthh01.tga"), tga())
	for _, path := range []string{dir, zip} {
		t.Run(filepath.Base(path), func(t *testing.T) {
			alias := filepath.Dir(path) + string(filepath.Separator) + "." + string(filepath.Separator) + filepath.Base(path)
			inputs := map[string]string{"redrob": path, "citizens": alias, "gear": path, "carth": carth}
			out := filepath.Join(t.TempDir(), "out")
			scans := 0
			must(t, BuildWithOptions(inputs, out, Options{Speech: true}, func(msg string) {
				if strings.HasSuffix(msg, " · проверка") {
					scans++
				}
			}))
			var m manifest
			must(t, json.Unmarshal(read(t, filepath.Join(out, "spire-manifest.json")), &m))
			got := map[string]string{}
			for _, file := range m.Files {
				got[file.Name] = file.Source
			}
			if scans != 2 || got["pmha01.tga"] != "redrob" || got["n_selkath01.tpc"] != "citizens" ||
				got["w_blstrrfl_001.tga"] != "gear" || got["p_carthh01.tga"] != "carth" || got["p_carthh01.tpc"] != "" {
				t.Fatal(scans, got)
			}
		})
	}
	var held []*os.File
	defer func() {
		for _, f := range held {
			f.Close()
		}
	}()
	must(t, inventory{}.scanInputs(map[string]string{"redrob": zip, "citizens": zip, "gear": zip},
		filepath.Join(root, "other"), &held, func(string) {}))
	if len(held) != 1 {
		t.Fatalf("shared ZIP opened %d times", len(held))
	}
}

func TestSharedInputRefusals(t *testing.T) {
	root := t.TempDir()
	src, out := filepath.Join(root, "pack.zip"), filepath.Join(root, "out")
	inputs := map[string]string{"redrob": src, "gear": src, "citizens": src}
	files := map[string][]byte{"pmha01.tga": tga(), "n_bith01.tga": tga(), "TSLPatcher/pmbc01.tpc": tpc()}
	archive(t, src, files)
	reject(t, inputs, out, "Броня, оружие, дроиды — Нет поддерживаемых")
	files["pmbc01.tpc"] = tpc()
	files["n_bith.mdl"] = model()
	archive(t, src, files)
	reject(t, inputs, out, "MDX")
	files["n_bith.mdx"] = []byte("mesh")
	files["../unrelated.txt"] = []byte("invalid")
	archive(t, src, files)
	reject(t, inputs, out, "ZIP")
	override := filepath.Join(root, "TSLPatcher", "Override")
	write(t, filepath.Join(override, "pmha01.tga"), tga())
	write(t, filepath.Join(override, "pmbc01.tpc"), tpc())
	reject(t, map[string]string{"redrob": override, "gear": override}, out, "KOTOR I")
}

func TestDistinctInputCase(t *testing.T) {
	root := t.TempDir()
	a, b := filepath.Join(root, "Models"), filepath.Join(root, "models")
	write(t, filepath.Join(a, "pmha01.tga"), tga())
	write(t, filepath.Join(b, "n_bith01.tga"), tga())
	must(t, Build(map[string]string{"redrob": a, "citizens": b}, filepath.Join(root, "out"), nil))
}
