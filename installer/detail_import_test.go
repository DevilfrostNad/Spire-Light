package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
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

func TestEffectiveDetailFollowsActiveImport(t *testing.T) {
	prefix := strings.TrimPrefix(modelDir, "App/") + "/Override/"
	all := modelDetail{People: true, Armor: true, Weapons: true, Droids: true}
	s := session{
		base: installation{Enhanced: true, Models: true, Files: map[string]string{
			prefix + "P_BastilaBB.mdl":                "clothing",
			prefix + "n_sithsoldier.mdl":              "armor",
			"Mods/other/Override/w_blstrpstl_001.mdl": "unrelated",
		}},
		p: preferences{Geometry: true, Detail: all, ModelFiles: map[string]string{
			"Override/P_CarthH.MDL":        "head",
			"Override/C_DrdProt.mdl":       "droid",
			"Override/w_blstrpstl_001.tga": "texture",
		}},
	}
	check := func(want string, geometry bool) {
		t.Helper()
		requested, smoothing := s.p.Detail, s.p.Geometry
		i := s.effective()
		if i.detail.flag() != want || i.Geometry != geometry {
			t.Fatalf("got %s, smoothing=%v, want %s, smoothing=%v", i.detail.flag(), i.Geometry, want, geometry)
		}
		env := i.environment(s.root)
		mode := "off"
		if geometry {
			mode = "on"
		}
		if !slices.Contains(env, "KJK_SPIRE_DETAIL="+want) || !slices.Contains(env, "KJK_SPIRE_MODELS="+mode) {
			t.Fatal("effective settings did not reach KJK")
		}
		if s.p.Detail != requested || s.p.Geometry != smoothing {
			t.Fatal("launch changed saved detail preferences")
		}
	}
	check(all.flag(), false)
	s.p.Characters = true
	check("weapons,droids", false)
	s.p.LocalModels = true
	check("armor,weapons", false)
	s.p.Characters = false
	check(all.flag(), false)
	s.p.Detail = modelDetail{}
	check("off", true)
	s.p.Characters = true
	check("off", false) // An imported head also blocks basic smoothing alone.
	s.p.Detail = all
	check("armor,weapons", false)
	s.p.ModelFiles = map[string]string{
		"Override/p_carthh01.tga": "texture", "Override/p_carthh01_slp.tga": "mask",
		"models/p_carthh.toml": "motion", "Override/p_carthh.mdx": "sidecar",
	}
	check(all.flag(), false)
	s.p.Detail.People = false
	check("armor,weapons,droids", true)
	s.p.ModelFiles["Override/w_blstrpstl_001.mdl"] = "weapon"
	check("armor,droids", true)
	s.p.LocalModels = false
	check("weapons,droids", false)
	s.p.Characters = false
	check("armor,weapons,droids", true)
}
