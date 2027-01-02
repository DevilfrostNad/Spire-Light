package characters

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
)

func TestGearFolderAndArchive(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "Мой набор")
	assets := map[string][]byte{
		"Броня/PMBCS.mdl": model(), "Броня/PMBCS.mdx": []byte("mesh"),
		"Броня/PMBCM.mdl": model(), "Броня/PMBCM.mdx": []byte("mesh"),
		"Броня/PMBCL.mdl": model(), "Броня/PMBCL.mdx": []byte("mesh"),
		"Броня/PMBC03.tga": tga(), "Броня/PMBC03.txi": []byte("mipmap 1"),
		"Броня/PMBC03_n.tpc": syntheticDXT(8), "Броня/PMBC03_rm.tpc": syntheticDXT(16),
		"Броня/PMBC03_rm.txi": []byte("mipmap 1"), "Броня/PMBC01.tpc": tpc(),
		"Другой класс/PFBD08.tga": tga(), "Другой класс/PFBD08_h.tga": tga(),
		"Мантии/PMBIS.mdl": model(), "Мантии/PMBIS.mdx": []byte("mesh"),
		"Мантии/PMBIM.mdl": model(), "Мантии/PMBIM.mdx": []byte("mesh"),
		"Мантии/PMBIL.mdl": model(), "Мантии/PMBIL.mdx": []byte("mesh"),
		"Мантии/PMBI01.tpc": tpc(), "Мантии/PMBI01.txi": []byte("mipmap 1"),
		"Мантии/PMBI01_n.tpc": syntheticDXT(8), "Мантии/PMBI01_rm.tga": tga(),
		"Мантии/PMBI01_rm.txi": []byte("mipmap 1"), "Мантии/PMBI02.tga": tga(),
		"Женские/PFBI03.TGA": tga(), "Женские/PFBI03_h.tpc": tpc(),
		"Женские/PFBI04.tga": tga(), "Женские/PFBI04_e.tga": tga(),
		"Ситхи/N_SithSoldier.mdl": model(), "Ситхи/N_SithSoldier.mdx": []byte("mesh"),
		"Ситхи/N_SithSoldier01.tga": tga(), "Ситхи/N_SithSoldier01_rm.tga": tga(),
		"Мандалорцы/N_Mandalorian01.TPC": tpc(), "Мандалорцы/N_Mandalorian01_rm.tga": tga(),
		"Мандалорцы/N_Mandalorian02.tpc": tpc(), "Мандалорцы/N_Mandalorian02_n.tpc": tpc(),
		"Мандалорцы/N_Mandalorian03.tpc": tpc(), "Мандалорцы/N_Mandalorian03.txi": []byte("mipmap 1"),
		"Оружие/W_BlstrPstl_001.mdl": model(), "Оружие/W_BlstrPstl_001.MDX": []byte("mesh"),
		"Оружие/W_BlstrPstl_001.TPC": tpc(), "Оружие/W_BlstrPstl_001_E.TGA": tga(),
		"Бластер/W_BlstrPstl_002.tga": tga(), "Меч/W_ShortSwrd_001.tpc": tpc(),
		"Дроиды/C_DrdProt.mdl": model(), "Дроиды/C_DrdProt.mdx": []byte("mesh"),
		"Дроиды/C_DrdProt04.tga": tga(), "Дроиды/C_DrdProt04_n.tpc": tpc(),
		"T3/P_T3M3.mdl": model(), "T3/P_T3M3.mdx": []byte("mesh"),
		"HK/P_HK47_01.tga": tga(), "HK/P_HK47_01_h.tpc": tpc(),
		"Бой/C_DrdAssassin01.tga": tga(), "Бой/C_DrdAssassin01_rm.tpc": tpc(),
	}
	files := map[string][]byte{}
	want := map[string][]byte{}
	for name, data := range assets {
		files[name] = data
		want[strings.ToLower(path.Base(name))] = data
	}
	for _, ignored := range []string{
		"KOTOR II/pmbc03.tga", "TSL only/p_hk47_01.tga", "old/Backup 2025/PFBD08.tga",
		"KOTOR II/N_Mandalorian01.tpc", "TSLPatcher/N_Mandalorian02.tpc", "Backup/N_Mandalorian03.tpc",
		"Мандалорцы/N_Mandalorian.mdl", "Мандалорцы/N_Mandalorian.mdx", "Мандалорцы/N_Mandalorian04.tpc",
		"KOTOR II/PMBI01.tpc", "TSL/PMBIS.mdl", "Мантии/PMBIS.tga", "Мантии/PFBJ01.tga",
		"Мантии/PMBJL.mdl", "Мантии/PMBJL.mdx", "Мантии/PMBI05.tga", "Женские/PFBI04_slp.tga",
		"tslpatchdata/C_DrdWar.mdl", "N_TraskH.mdl", "W_LghtSbr_001.tga", "P_T3M4_01.tga",
		"p_hK47_01.tga", "patch.exe", "P_T3M3.ncs", "C_DrdWar.nss", "globalcat.2da", "mod.toml",
	} {
		files[ignored] = []byte("must not be copied")
	}
	for name, data := range files {
		write(t, filepath.Join(src, name), data)
	}
	archive(t, src+".ZIP", files)
	var report []byte
	for _, input := range []string{src, src + ".ZIP"} {
		out := filepath.Join(root, filepath.Base(input)+"-built")
		must(t, BuildWithOptions(map[string]string{"gear": input}, out, Options{FacialAnimation: true}, nil))
		data := read(t, filepath.Join(out, "spire-manifest.json"))
		if report != nil && !bytes.Equal(report, data) {
			t.Fatal("folder and ZIP produced different inventories")
		}
		report = data
		var m manifest
		must(t, json.Unmarshal(data, &m))
		source := m.Sources["gear"]
		if len(m.Sources) != 1 || source["label"] != "Броня, оружие, дроиды" || source["author"] != "Свой набор" ||
			source["version"] != "local" || source["url"] != "" || bytes.Contains(data, []byte("Мой набор")) {
			t.Fatal(m.Sources)
		}
		list, err := os.ReadDir(filepath.Join(out, "Override"))
		must(t, err)
		if len(list) != len(want) || len(m.Files) != len(want) || len(m.Decisions) != 4 {
			t.Fatalf("unexpected files or groups: %+v", m)
		}
		for i, family := range []string{"armor", "robes", "weapons", "droids"} {
			if d := m.Decisions[i]; d.Family != family || d.Winner != "gear" {
				t.Fatal("unexpected gear decision", d)
			}
		}
		for _, f := range m.Files {
			robe := strings.HasPrefix(f.Name, "pmbi") || strings.HasPrefix(f.Name, "pfbi")
			if robe != (f.Family == "robes") {
				t.Fatal("wrong robe family", f)
			}
			if f.Source != "gear" || f.Generated || !bytes.Equal(read(t, filepath.Join(out, "Override", f.Name)), want[f.Name]) {
				t.Fatal(f)
			}
		}
	}
}

func TestGearAllowlist(t *testing.T) {
	for family, names := range map[string][]string{
		"armor": {"pmbcs.mdl", "pfbhl.mdx", "n_sithsoldier.mdl", "n_sithsoldier03.tga", "pfbc07.tga", "pmbd08.tpc",
			"pfbe08.txi", "pmbf07.tga", "pfbg06_h.tpc", "pmbh07_rm.tga",
			"n_mandalorian01.tpc", "n_mandalorian02.tga", "n_mandalorian03.txi", "n_mandalorian01_rm.tga",
			"n_mandalorian02_n.tpc", "n_mandalorian03_e.txi", "n_mandalorian03_h.tga"},
		"robes": {"pmbis.mdl", "pmbim.mdx", "pmbil.mdl", "pfbis.mdx", "pfbim.mdl", "pfbil.mdx",
			"pmbi01.tga", "pfbi02.tpc", "pmbi03_n.tga", "pfbi04_rm.tpc", "pfbi01_h.txi", "pmbi04_e.tga"},
		"weapons": {"w_blstrpstl_005.tga", "w_blstrcrbn_005.mdx", "w_blstrrfl_005.mdl", "w_hvyblstr_005.tpc",
			"w_lngswrd_005.txi", "w_rptnblstr_003.tga", "w_shortswrd_003_n.tpc", "w_hvrptbltr_002.tga",
			"w_vbroswrd_006.mdl", "w_vbroshort_004_e.txi"},
		"droids": {"p_t3m3.mdx", "p_t3m3_01.tga", "p_hk47.mdl", "p_hk47_01.tpc", "c_drdprot04.tpc",
			"c_drdwar05_e.tga", "c_drdastro03.tga", "c_drdprobe01.tga", "c_drdsentry01.tga", "c_drdassassin01_rm.txi"},
	} {
		for _, name := range names {
			for _, src := range Sources {
				got := classify(src.Key, "k1/override", name)
				if got != "" && src.Key != "gear" || src.Key == "gear" && got != family {
					t.Errorf("%s matched %q for %s", name, got, src.Key)
				}
			}
		}
	}
	for _, name := range []string{
		"pmbc.mdl", "pmbc01.mdx", "pfbcm01.tga", "pmbc08.tga", "pmbg07.tpc", "pfbmm.mdl",
		"pmbi.mdl", "pfbi01.mdx", "pmbix.mdl", "pfbis01.tga", "pmbi00.tpc", "pfbi05_n.tga",
		"pmbi1.tga", "pmbi001.tga", "pfbi04_slp.tga", "pmbi01_bump.txi", "pmbi01_n_n.tpc",
		"pmbjs.mdl", "pfbjl.mdx", "pmbj01.tga", "pfbj04_rm.tpc",
		"n_sithsoldr.mdl", "n_sithsoldier04.tga", "pmbbm01.tpc", "p_carthh.mdl", "n_repsold.mdx",
		"n_mandalorian.mdl", "n_mandalorian.mdx", "n_mandalorian01.mdl", "n_mandalorian03.mdx",
		"n_mandalorian.tpc", "n_mandalorian1.tpc", "n_mandalorian00.tpc", "n_mandalorian04.tga",
		"n_mandalorian04_rm.tga", "n_mandalorian01_slp.tga", "n_mandalorian02_n_h.tpc", "n_mandalore01.tpc",
		"p_t3m4.mdl", "p_t3m4_01.tga", "p_hk4701.tga", "c_drdprot01.mdl", "c_drdwar06.tpc", "c_drdastro04.tga",
		"c_drdsentry.tga", "c_drdprobe01_slp.tga", "c_drdprobe01_n_n.tga", "p_hk47_01_bump.txi",
		"w_lghtsbr_001.mdl", "w_shortsbr_001.tpc", "w_dblsbr_001.mdx", "w_lsabreblue01.tga",
		"w_blstrpstl_000.mdl", "w_blstrpstl_006.tga", "w_blstrrfl_006.tga", "w_shortswrd_001.exe",
		"w_blstrpstl_001_rm.mdl", "w_blstrcrbn_001.dds", "iw_lngswrd_001.tga", "w_vbroswrd_007.tga",
	} {
		if got := classify("gear", "", name); got != "" {
			t.Errorf("unexpected %s as %s", name, got)
		}
	}
}

func TestGearIsolation(t *testing.T) {
	k2 := model()
	binary.LittleEndian.PutUint32(k2[12:], 4_285_872)
	wide := append(tga(), 0, 0, 0)
	wide[12] = 2
	for _, tc := range []struct {
		label, want string
		files       map[string][]byte
	}{
		{"missing MDX", "MDX", map[string][]byte{"pmbcm.mdl": model()}},
		{"wrong buffer", "Размер MDX", map[string][]byte{"c_drdprot.mdl": model(), "c_drdprot.mdx": []byte("bad")}},
		{"K2 model", "KOTOR II", map[string][]byte{"p_hk47.mdl": k2, "p_hk47.mdx": []byte("mesh")}},
		{"split pair", "MDX", map[string][]byte{"a/p_hk47.mdl": model(), "b/p_hk47.mdx": []byte("mesh")}},
		{"armor texture", "разных папках", map[string][]byte{"a/pmbcl.mdl": model(), "a/pmbcl.mdx": []byte("mesh"), "b/pmbc01.tga": tga()}},
		{"Mandalorian folders", "разных папках", map[string][]byte{"a/n_mandalorian01.tpc": tpc(), "b/n_mandalorian02.tpc": tpc()}},
		{"Mandalorian base", "базовая текстура n_mandalorian03", map[string][]byte{"n_mandalorian01.tpc": tpc(), "n_mandalorian03_rm.tga": tga()}},
		{"armor sizes", "разных папках", map[string][]byte{"a/pfbhs.mdl": model(), "a/pfbhs.mdx": []byte("mesh"), "b/pfbhl.mdl": model(), "b/pfbhl.mdx": []byte("mesh")}},
		{"robe sizes", "разных папках", map[string][]byte{"a/pfbis.mdl": model(), "a/pfbis.mdx": []byte("mesh"), "b/pfbil.mdl": model(), "b/pfbil.mdx": []byte("mesh")}},
		{"robe texture", "разных папках", map[string][]byte{"a/pmbim.mdl": model(), "a/pmbim.mdx": []byte("mesh"), "b/pmbi04.tga": tga()}},
		{"robe variants", "разных папках", map[string][]byte{"a/pfbi01.tpc": tpc(), "b/pfbi02.tga": tga()}},
		{"robe base", "базовая", map[string][]byte{"pmbi04.tga": tga(), "pfbi04_n.tga": tga()}},
		{"robe pair in mixed set", "MDX", map[string][]byte{"pmbil.mdl": model(), "pmbh01.tga": tga()}},
		{"droid texture", "разных папках", map[string][]byte{"a/c_drdwar.mdl": model(), "a/c_drdwar.mdx": []byte("mesh"), "b/c_drdwar03.tpc": tpc()}},
		{"HK texture", "разных папках", map[string][]byte{"p_hk47.mdl": model(), "p_hk47.mdx": []byte("mesh"), "b/p_hk47_01.tga": tga()}},
		{"wrong variant", "базовая", map[string][]byte{"pmbc03.tga": tga(), "pmbc01_e.tpc": tpc()}},
		{"wrong weapon", "базовая", map[string][]byte{"w_blstrpstl_001.tpc": tpc(), "w_blstrpstl_002_n.tga": tga()}},
		{"TXI", "TXI", map[string][]byte{"c_drdprot01.tpc": tpc(), "c_drdprot02.txi": []byte("mipmap 1")}},
		{"two formats", "TGA", map[string][]byte{"pfbg02.tga": tga(), "pfbg02.tpc": tpc()}},
		{"different UV", "Пропорции", map[string][]byte{"p_t3m3_01.tga": tga(), "p_t3m3_01_n.tga": wide}},
		{"escaping path", "ZIP", map[string][]byte{"../pmbc01.tga": tga()}},
		{"unrelated", "Нет поддерживаемых", map[string][]byte{"p_t3m4_01.tga": tga(), "w_lghtsbr_001.mdl": model(), "main.ncs": []byte("skip")}},
	} {
		t.Run(tc.label, func(t *testing.T) {
			root := t.TempDir()
			input := filepath.Join(root, "pack.zip")
			archive(t, input, tc.files)
			reject(t, map[string]string{"gear": input}, filepath.Join(root, "out"), tc.want)
		})
	}
}

func TestIsWeaponBase(t *testing.T) {
	for _, name := range []string{"W_BlstrRfl_001.MDL", "w_blstrrfl_001.mdx", "w_hvrptbltr_002.tpc", "w_vbroswrd_006.tga"} {
		if !IsWeaponBase(name) {
			t.Error(name)
		}
	}
	for _, name := range []string{
		"w_blstrrfl_001.TXI", "W_BlstrRfl_001_RM.TGA", "w_blstrrfl_001_e.tpc",
		"w_blstrrfl_001_n.tga", "w_blstrrfl_001_h.tga", "w_blstrrfl_006.mdl",
		"w_lghtsbr_001.tga", "c_drdwar04.tga", "sub/w_blstrrfl_001.mdl",
	} {
		if IsWeaponBase(name) {
			t.Error(name)
		}
	}
}

func TestGearSourceFolders(t *testing.T) {
	for _, parent := range []string{"kotor ii", "k2 only", "swkotor2/override", "mods/the sith lords",
		"tsl", "tslpatcher", "tslpatchdata", "tslrcm", "__macosx", "backup", "backup_001", ".old", "hidden.", "hidden "} {
		if classify("gear", parent, "pmbc01.tga") != "" {
			t.Error(parent)
		}
	}
	root := t.TempDir()
	dir, zip := filepath.Join(root, "KOTOR II"), filepath.Join(root, "Droids (TSL).zip")
	write(t, filepath.Join(dir, "p_hk47_01.tga"), tga())
	archive(t, zip, map[string][]byte{"p_hk47_01.tpc": tpc()})
	for _, input := range []string{dir, zip} {
		reject(t, map[string]string{"gear": input}, filepath.Join(root, "out"), "KOTOR I")
	}
}
