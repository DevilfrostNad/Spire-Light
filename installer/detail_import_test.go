package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestCitizenInstallerSmoothing(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		for _, mesh := range []bool{false, true} {
			setup, o := testInstaller(t)
			putDetailEngine(t, setup, stockHeadsVersion)
			src := portraitInputs(t)["redrob"]
			putTest(t, filepath.Join(src, "n_selkath01.tga"), readTest(t, filepath.Join(src, "n_repsold01.tga")))
			if mesh {
				for _, ext := range []string{".mdl", ".mdx"} {
					putTest(t, filepath.Join(src, "n_selkath"+ext), readTest(t, filepath.Join(src, "N_TraskH"+ext)))
				}
			}
			o.Geometry, o.Inputs = enabled, map[string]string{"citizens": src}
			record := installTest(t, setup, o)
			s, err := loadSession(setup.root, record)
			testOK(t, err)
			if !s.p.Characters || s.p.Geometry != enabled || s.effective().Geometry != (enabled && !mesh) {
				t.Fatalf("unexpected smoothing after install (enabled=%v mesh=%v)", enabled, mesh)
			}
			s.p.Characters = false
			testOK(t, s.store(""))
			s, err = loadSession(setup.root, record)
			testOK(t, err)
			if s.effective().Geometry != enabled {
				t.Fatal("disabled citizen pack changed smoothing preference")
			}
		}
	}
}

func TestSelectiveHeadDetail(t *testing.T) {
	s := session{
		stockHeadsSupport: true, base: installation{Enhanced: true},
		p: preferences{Characters: true, LocalModels: true, Geometry: true,
			Detail: modelDetail{People: true, Armor: true, Weapons: true, Droids: true}},
	}
	check := func(want string, geometry bool) {
		t.Helper()
		before := s.p.Detail
		i := s.effective()
		if i.detail.flag() != want || i.Geometry != geometry || !slices.Contains(i.environment(s.root), "KJK_SPIRE_DETAIL="+want) {
			t.Fatalf("files %v got %+v smoothing=%v want %s smoothing=%v", s.p.ModelFiles, i.detail, i.Geometry, want, geometry)
		}
		if s.p.Detail != before || s.p.Detail.stockHeads || !s.p.Geometry {
			t.Fatal("filter changed user choices")
		}
	}
	const all = "people,armor,weapons,droids"
	const protected = "people-stock-heads,armor,weapons,droids"
	for _, head := range []string{"p_carthh", "N_TRASKH", "p_bastilah", "n_dorakh", "p_candh", "p_joleeh", "p_juhanih", "p_missionh",
		"n_repsoldh", "n_repsold_fh", "pfhc01", "pmha05", "N_DustilH", "N_UthuraH"} {
		s.p.ModelFiles = map[string]string{"Override/" + head + ".MDL": "mesh", "Override/" + head + ".mdx": "data"}
		check(protected, false)
	}
	for _, body := range []string{"p_bastilabb", "p_candbb", "p_joleebb", "p_juhanibb", "p_missionbb", "n_repsold_f", "p_carthbb",
		"pmhxx1", "p_unknownh", "n_bith", "n_selkath"} {
		s.p.ModelFiles = map[string]string{"Override/p_carthh.mdl": "head", "Override/" + body + ".mdl": "body"}
		check("armor,weapons,droids", false)
	}
	s.p.ModelFiles = map[string]string{"Override/p_carthh01.tga": "skin", "Override/p_carthh.mdx": "sidecar"}
	check(all, false)
	s.p.ModelFiles["Override/P_CarthH.mdl"] = "head"
	s.p.ModelFiles["Override/w_blstrrfl_001.mdl"] = "rifle"
	check("people-stock-heads,armor,droids", false)
	s.stockHeadsSupport = false
	check("armor,droids", false)
	s.stockHeadsSupport = true
	s.p.Characters = false
	check(all, false)
	s.p.Detail.People = false
	check("armor,weapons,droids", true)
	s.p.Characters = true
	check("armor,droids", false)
}

func putDetailEngine(t *testing.T, setup installer, version string) {
	t.Helper()
	files := testPlayer(t)
	var manifest map[string]string
	testOK(t, json.Unmarshal([]byte(files["SPIRE-ENGINE.json"]), &manifest))
	manifest["edges_sha256"], manifest["photo_sha256"], manifest["speech_sha256"] = edgePatch, photoPatch, speechPatch
	for _, build := range combinedTests {
		if build.field != "" {
			manifest[build.field] = build.digest
		}
		if build.version == version {
			break
		}
	}
	manifest["spire"] = version
	raw, err := json.Marshal(manifest)
	testOK(t, err)
	files["SPIRE-ENGINE.json"] = string(raw)
	putZip(t, setup.data, "engine.zip", files)
}

func TestStockHeadPreferenceRoundTrip(t *testing.T) {
	for _, local := range []bool{false, true} {
		setup, o := testInstaller(t)
		putDetailEngine(t, setup, stockHeadsVersion)
		record := installTest(t, setup, o)
		s, err := loadSession(setup.root, record)
		testOK(t, err)
		if !s.stockHeadsSupport {
			t.Fatal("missing dev.14 support")
		}
		want := modelDetail{People: true, Armor: true}
		s.p.Detail = want
		testOK(t, s.store(""))
		src := portraitInputs(t)
		if local {
			testOK(t, s.changeModels(src, nil))
		} else {
			o.Inputs = src
			record = installTest(t, setup, o)
		}
		s, err = loadSession(setup.root, record)
		testOK(t, err)
		if s.p.LocalModels != local || s.p.Detail != want || !s.p.Geometry || s.effective().detail.flag() != "people-stock-heads,armor" {
			t.Fatalf("lost settings on import (local=%v): %+v", local, s.p)
		}
		s.p.Characters = false
		testOK(t, s.store(""))
		s, err = loadSession(setup.root, record)
		testOK(t, err)
		if s.effective().detail != want {
			t.Fatal("head pause survived pack disable")
		}
		s.p.Characters = true
		if s.effective().detail.flag() != "people-stock-heads,armor" {
			t.Fatal("head protection not restored")
		}
	}
}

func TestSelectivePeopleDetail(t *testing.T) {
	all := modelDetail{People: true, Armor: true, Weapons: true, Droids: true}
	s := session{
		stockHeadsSupport: true, stockPeopleSupport: true, base: installation{Enhanced: true},
		p: preferences{Characters: true, LocalModels: true, Geometry: true, Detail: all},
	}
	check := func(want string) {
		t.Helper()
		before := s.p.Detail
		i := s.effective()
		env := i.environment(s.root)
		if i.detail.flag() != want || i.Geometry || !slices.Contains(env, "KJK_SPIRE_DETAIL="+want) ||
			!slices.Contains(env, "KJK_SPIRE_MODELS=off") || s.p.Detail != before || !s.p.Geometry {
			t.Fatalf("files %v got %+v, smoothing=%v, want %s", s.p.ModelFiles, i.detail, i.Geometry, want)
		}
	}
	const protected = "people-stock-only,armor,weapons,droids"
	for _, body := range []string{"N_RepSold", "p_carthbb", "PFBBM", "p_missionbb", "pmbim", "p_unknownh", "N_Bith", "N_Selkath"} {
		s.p.ModelFiles = map[string]string{"Override/" + body + ".MDL": "mesh", "Override/" + body + ".mdx": "buffer"}
		check(protected)
		s.p.ModelFiles["Override/P_CarthH.mdl"] = "head"
		check(protected)
		s.p.Detail.People = false
		check("armor,weapons,droids")
		s.p.Detail = all
	}
	s.p.ModelFiles = map[string]string{"Override/n_traskh.mdl": "head", "Override/P_CarthH.mdl": "head",
		"Override/n_dustilh.mdl": "head", "Override/N_UthuraH.MDL": "head",
		"Override/n_repsold01.tga": "cloth", "Override/n_repsold.mdx": "sidecar"}
	check("people-stock-heads,armor,weapons,droids")
	s.p.ModelFiles["Override/n_repsold.mdl"] = "body"
	s.p.ModelFiles["Override/W_BlstrRfl_001.mdl"] = "rifle"
	s.p.ModelFiles["Override/C_DrdProt.mdl"] = "droid"
	s.p.ModelFiles["Override/PFBCM.mdl"] = "armor"
	check("people-stock-only")
	s.stockPeopleSupport = false
	check("off")
	s.stockHeadsSupport = false
	check("off")
	s.p.Characters = false
	check(all.flag())
}

func detailClothingInputs(t *testing.T) map[string]string {
	t.Helper()
	src := portraitInputs(t)
	for _, ext := range []string{".mdl", ".mdx"} {
		original := readTest(t, filepath.Join(src["redrob"], "N_TraskH"+ext))
		putTest(t, filepath.Join(src["redrob"], "N_RepSold"+ext), original)
	}
	return src
}

func TestStockPeopleLegacyImport(t *testing.T) {
	setup, o := testInstaller(t)
	putDetailEngine(t, setup, arrowsVersion)
	o.Inputs = detailClothingInputs(t)
	record := installTest(t, setup, o)
	s, err := loadSession(setup.root, record)
	testOK(t, err)
	if !s.p.Characters || s.p.Detail.People || s.effective().Geometry {
		t.Fatal("first import enabled detail or smoothed a replacement")
	}
	s.p.Detail = modelDetail{Armor: true}
	testOK(t, s.store(""))
	putDetailEngine(t, setup, stockPeopleVersion)
	testOK(t, setup.upgrade(record))
	record, err = readRecord(setup.root)
	testOK(t, err)
	s, err = loadSession(setup.root, record)
	testOK(t, err)
	if i := s.effective(); s.p.Detail.People || i.detail.flag() != "armor" || i.Geometry {
		t.Fatal("upgrade enabled smoothing or detail for a legacy import")
	}
	s.p.Detail.People = true
	testOK(t, s.store(""))
	if s.effective().detail.flag() != "people-stock-only,armor" {
		t.Fatal("legacy import was not protected after opting in")
	}
	manifest := filepath.Join(setup.root, "App", "Engine", "SPIRE-ENGINE.json")
	putTest(t, manifest, readTest(t, manifest)+"\n")
	s, err = loadSession(setup.root, record)
	testOK(t, err)
	if i := s.effective(); !s.p.Detail.People || i.detail.flag() != "armor" || i.Geometry {
		t.Fatal("unverified engine enabled a selective pass or lost the preference")
	}
}

func TestStockPeoplePreferenceRoundTrip(t *testing.T) {
	for _, tc := range []struct {
		name           string
		local, upgrade bool
	}{
		{"installer", false, false}, {"launcher", true, false},
		{"upgrade-installer", false, true}, {"upgrade-launcher", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setup, o := testInstaller(t)
			version := stockPeopleVersion
			if tc.upgrade {
				version = stockHeadsVersion
			}
			putDetailEngine(t, setup, version)
			record := installTest(t, setup, o)
			s, err := loadSession(setup.root, record)
			testOK(t, err)
			want := modelDetail{People: true, Armor: true}
			s.p.Detail = want
			testOK(t, s.store(""))
			src := detailClothingInputs(t)
			if tc.local {
				testOK(t, s.changeModels(src, nil))
			} else {
				o.Inputs = src
				record = installTest(t, setup, o)
			}
			reload := func(flag string) {
				t.Helper()
				s, err = loadSession(setup.root, record)
				testOK(t, err)
				i := s.effective()
				if s.p.Detail != want || !s.p.Geometry || i.Geometry || i.detail.flag() != flag {
					t.Fatalf("saved %+v, active %+v, want %s", s.p.Detail, i.detail, flag)
				}
			}
			if tc.upgrade {
				reload("armor")
				putDetailEngine(t, setup, stockPeopleVersion)
				testOK(t, setup.upgrade(record))
				record, err = readRecord(setup.root)
				testOK(t, err)
			}
			reload("people-stock-only,armor")
			if s.p.LocalModels != tc.local || !s.stockPeopleSupport || !s.stockHeadsSupport {
				t.Fatal("wrong model source or player capabilities")
			}
			s.p.Characters = false
			testOK(t, s.store(""))
			reload("people,armor")
			s.p.Characters = true
			testOK(t, s.store(""))
			reload("people-stock-only,armor")
			testOK(t, s.changeModels(portraitInputs(t), nil))
			reload("people-stock-heads,armor")
			testOK(t, s.changeModels(nil, nil))
			if tc.local {
				reload("people,armor")
			} else {
				reload("people-stock-only,armor")
			}
		})
	}
}

func TestStockGearSelection(t *testing.T) {
	s := session{
		base: installation{Enhanced: true}, stockGearSupport: true, stockPeopleSupport: true, stockHeadsSupport: true,
		p: preferences{Characters: true, LocalModels: true, Geometry: true,
			Detail: modelDetail{Armor: true, Weapons: true, Droids: true}},
	}
	check := func(want string, geometry bool) {
		t.Helper()
		before := s.p.Detail
		i := s.effective()
		if i.detail.flag() != want || i.Geometry != geometry || !slices.Contains(i.environment(s.root), "KJK_SPIRE_DETAIL="+want) {
			t.Fatalf("files %v got %+v smoothing=%v want %s smoothing=%v", s.p.ModelFiles, i.detail, i.Geometry, want, geometry)
		}
		if before != s.p.Detail || !s.p.Geometry {
			t.Fatal("filter changed user choices")
		}
	}
	const gear = "armor,weapons,droids,stock-only"
	s.p.ModelFiles = map[string]string{
		"Override/p_carthh01.tga": "texture", "Override/n_repsold.mdx": "sidecar",
		"Override/n_sithsoldier.mdl": "armor", "Override/W_BlstrRfl_001.MDL": "weapon",
		"Override/C_DrdProt.mdl": "droid",
	}
	check(gear, true)
	for _, file := range []string{"Override/P_CarthH.MDL", "Override/n_repsold.mdl"} {
		s.p.ModelFiles[file] = "mesh"
		check(gear, false)
		s.p.Detail.People = true
		check("people,"+gear, false)
		s.p.Detail.People = false
		delete(s.p.ModelFiles, file)
	}
	s.p.Characters = false
	s.p.K1R = true
	check(gear, true)
	s.p.K1R, s.p.Russian, s.p.UseOverride = false, true, true
	check(gear, true)
	s.p.Detail = modelDetail{}
	check("off", true)
	s.p.Characters = true
	s.p.ModelFiles["Override/n_bith.mdl"] = "mesh"
	check("off", false)
}

func TestStockGearImportAndUpgrade(t *testing.T) {
	setup, o := testInstaller(t)
	putDetailEngine(t, setup, stockPeopleVersion)
	record := installTest(t, setup, o)
	s, err := loadSession(setup.root, record)
	testOK(t, err)
	all := modelDetail{People: true, Armor: true, Weapons: true, Droids: true}
	s.p.Detail = all
	inputs := detailClothingInputs(t)
	src := inputs["redrob"]
	inputs["gear"] = src
	for _, ext := range []string{".mdl", ".mdx"} {
		data := readTest(t, filepath.Join(src, "N_TraskH"+ext))
		for _, model := range []string{"n_sithsoldier", "w_blstrpstl_001", "c_drdprot"} {
			putTest(t, filepath.Join(src, model+ext), data)
		}
	}
	testOK(t, s.changeModels(inputs, nil))
	check := func(want string, local bool) {
		t.Helper()
		s, err = loadSession(setup.root, record)
		testOK(t, err)
		i := s.effective()
		if s.p.Detail != all || s.p.LocalModels != local || !s.p.Geometry || i.Geometry || i.detail.flag() != want {
			t.Fatalf("local=%v saved %+v active %+v want %s", s.p.LocalModels, s.p.Detail, i.detail, want)
		}
	}
	check("people-stock-only", true)
	putDetailEngine(t, setup, stockGearVersion)
	testOK(t, setup.upgrade(record))
	record, err = readRecord(setup.root)
	testOK(t, err)
	const protected = "people,armor,weapons,droids,stock-only"
	check(protected, true)
	testOK(t, s.changeModels(nil, nil))
	o.Inputs = inputs
	record = installTest(t, setup, o)
	check(protected, false)
	testOK(t, s.changeModels(inputs, nil))
	check(protected, true)
	// A mismatched manifest must never send a new flag to an unverified engine.
	manifest := filepath.Join(setup.root, "App", "Engine", "SPIRE-ENGINE.json")
	putTest(t, manifest, readTest(t, manifest)+"\n")
	check("off", true)
}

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

func TestRobeReplacements(t *testing.T) {
	s := session{
		base: installation{Enhanced: true}, stockHeadsSupport: true,
		p: preferences{Characters: true, LocalModels: true, Geometry: true,
			Detail:     modelDetail{People: true, Armor: true, Weapons: true, Droids: true},
			ModelFiles: map[string]string{"Override/PFBI04.tpc": "texture"}},
	}
	if detail, _ := s.effectiveDetail(); detail.flag() != "people,armor,weapons,droids" {
		t.Fatal(detail)
	}
	for _, name := range []string{"Override/PMBIM.MDL", "Override/pfbil.mdl"} {
		s.p.ModelFiles[name] = "robe"
		if detail, smooth := s.effectiveDetail(); smooth || detail.flag() != "armor,weapons,droids" {
			t.Fatal(name, detail, smooth)
		}
		s.p.Detail.People = false
		if _, smooth := s.effectiveDetail(); smooth {
			t.Fatal("basic smoothing must also pause", name)
		}
		s.p.Detail.People = true
		delete(s.p.ModelFiles, name)
	}
	if detail, _ := s.effectiveDetail(); detail.flag() != "people,armor,weapons,droids" {
		t.Fatal("stock clothing did not return", detail)
	}
}

func TestReplacementGroups(t *testing.T) {
	d := modelDetail{People: true, Armor: true, Weapons: true, Droids: true}
	d.pauseReplacements(map[string]string{"Override/pfbcm.mdl": "", "Override/n_sithsoldier.mdl": "", "Override/p_t3m3.mdl": "", "Override/n_traskh.tga": "", "Override/w_blstrpstl_001.tpc": ""}, "", false, false)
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
