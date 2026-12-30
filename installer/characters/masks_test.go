package characters

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPortraitMasks(t *testing.T) {
	root := t.TempDir()
	input := filepath.Join(root, "персонажи.zip")
	mask := tga()
	mask[18], mask[19], mask[20] = 245, 127, 12
	colors := append(tga(), 123)
	colors[16] = 32
	names := []string{"N_TraskH", "P_CarthH01", "P_BastilaH04", "PMHA01", "PFHC05D3", "PMHB03D"}
	files := map[string][]byte{}
	for j, name := range names {
		files["ИГРА/"+name+".tpc"] = tpc()
		m := mask
		if j%2 == 1 {
			m = colors
		}
		files["игра/"+strings.ToLower(name)+"_SLP.TGA"] = m
	}
	excluded := []string{"n_repsold01_slp.tga", "n_repsoldh_slp.tga", "p_bastilah_slp.tga", "p_bastilah03_slp.tga", "p_bastilabb_slp.tga", "p_carthh_slp.tga", "p_carthh02_slp.tga", "p_carthbb01_slp.tga", "n_traskh01_slp.tga", "pmha06_slp.tga", "pfhc05d4_slp.tga", "pmhc03_n_slp.tga", "pmhc03_slp_n.tga", "n_dorakh_slp.tga", "n_traskh_slp.txi", "n_traskh_slp.tpc", "pmha01_slp.tga.exe"}
	for _, name := range excluded {
		files["Игра/"+name] = []byte("ignored")
	}
	archive(t, input, files)
	out := filepath.Join(root, "out")
	must(t, Build(map[string]string{"redrob": input}, out, nil))
	assets, err := os.ReadDir(filepath.Join(out, "Override"))
	must(t, err)
	if len(assets) != 2*len(names) {
		t.Fatal(assets)
	}
	for _, name := range names {
		id := strings.ToLower(name)
		if !bytes.Equal(read(t, filepath.Join(out, "Override", id+"_slp.tga")), files["игра/"+id+"_SLP.TGA"]) {
			t.Fatal(name)
		}
	}
}

func TestInvalidPortraitMasks(t *testing.T) {
	gray := tga()[:19]
	gray[2], gray[16] = 3, 8
	wide := append(tga(), 0, 0, 0)
	wide[12] = 2
	for _, tc := range []struct {
		name, want string
		files      map[string][]byte
	}{
		{"no base", "базовая", map[string][]byte{"n_traskh_slp.tga": tga()}},
		{"wrong folder", "базовая", map[string][]byte{"a/p_carthh01.tpc": tpc(), "b/p_carthh01_slp.tga": tga()}},
		{"different face", "базовая", map[string][]byte{"pmha01d1.tga": tga(), "pmha01d2_slp.tga": tga()}},
		{"different ratio", "Пропорции", map[string][]byte{"p_bastilah04.tpc": tpc(), "p_bastilah04_slp.tga": wide}},
		{"gray", "RGB", map[string][]byte{"n_traskh.tpc": tpc(), "n_traskh_slp.tga": gray}},
		{"rm tpc", "_rm", map[string][]byte{"N_TRASKH.TPC": tpc(), "n_traskh_slp.tga": tga(), "N_TraskH_RM.tpc": tpc()}},
		{"rm tga", "_rm", map[string][]byte{"pfha03.tga": tga(), "pfha03_slp.tga": tga(), "pfha03_rm.tga": tga()}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			in := filepath.Join(root, "pack.zip")
			archive(t, in, tc.files)
			reject(t, map[string]string{"redrob": in}, filepath.Join(root, "out"), tc.want)
		})
	}
}
