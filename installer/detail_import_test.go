package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGearImportKeepsUnrelatedDetail(t *testing.T) {
	setup, o := testInstaller(t)
	record := installTest(t, setup, o)
	s, err := loadSession(setup.root, record)
	testOK(t, err)
	all := modelDetail{People: true, Armor: true, Weapons: true, Droids: true}
	s.p.Detail = all
	inputs := portraitInputs(t)
	src := inputs["redrob"]
	dir := t.TempDir()
	for _, name := range []string{"mdl", "mdx"} {
		input, err := os.ReadFile(filepath.Join(src, "N_TraskH."+name))
		testOK(t, err)
		putTest(t, filepath.Join(dir, "w_blstrpstl_001."+name), string(input))
	}
	input, err := os.ReadFile(filepath.Join(src, "n_repsold01.tga"))
	testOK(t, err)
	putTest(t, filepath.Join(dir, "C_DrdProt01.tga"), string(input))
	before := snapshotTest(t, dir)
	testOK(t, s.changeModels(map[string]string{"gear": dir}, nil))
	s, err = loadSession(setup.root, record)
	testOK(t, err)
	if s.p.Detail.flag() != "people,armor,droids" || !s.p.Geometry || len(s.p.ModelFiles) == 0 || s.p.ModelFiles["Override/w_blstrpstl_001.mdx"] == "" || s.p.ModelFiles["Override/c_drdprot01.tga"] == "" {
		t.Fatal(s.p)
	}
	testOK(t, s.verifyModels())
	testOK(t, s.changeModels(nil, nil))
	s.p.Detail = all
	testOK(t, s.store(""))
	o.Inputs = map[string]string{"gear": dir}
	record = installTest(t, setup, o)
	s, err = loadSession(setup.root, record)
	testOK(t, err)
	if s.p.Detail.flag() != "people,armor,droids" || !s.p.Characters || !s.p.Geometry {
		t.Fatal(s.p)
	}
	unchangedTest(t, dir, before)
	s.p.Detail = all
	testOK(t, s.changeModels(inputs, nil))
	if s.p.Detail.flag() != "armor,weapons,droids" || s.p.Geometry {
		t.Fatal(s.p)
	}
}

func TestReplacementGroups(t *testing.T) {
	d := modelDetail{People: true, Armor: true, Weapons: true, Droids: true}
	d.pauseReplacements(map[string]string{"Override/pfbcm.mdl": "", "Override/n_sithsoldier.mdl": "", "Override/p_t3m3.mdl": "", "Override/n_traskh.tga": "", "Override/w_blstrpstl_001.tpc": ""}, "")
	if d.flag() != "people,weapons" {
		t.Fatal(d)
	}
}
