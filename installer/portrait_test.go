package main

import (
	"context"
	"encoding/binary"
	"path/filepath"
	"strings"
	"testing"

	"spirelight/characters"
	"spirelight/compare"
	"spirelight/mods"
)

// Header and pixels for importer tests. No game content.
func portraitInputs(t *testing.T) map[string]string {
	t.Helper()
	dir := t.TempDir()
	head := make([]byte, 320)
	binary.LittleEndian.PutUint32(head[4:], 308)
	binary.LittleEndian.PutUint32(head[8:], 4)
	binary.LittleEndian.PutUint32(head[12:], 4273776)
	binary.LittleEndian.PutUint32(head[52:], 196)
	putTest(t, filepath.Join(dir, "N_TraskH.mdl"), string(head))
	putTest(t, filepath.Join(dir, "N_TraskH.mdx"), "test")
	pixel := make([]byte, 21)
	pixel[2], pixel[12], pixel[14], pixel[16] = 2, 1, 1, 24
	for _, name := range []string{"n_repsold01", "n_repsold01_n", "n_repsold01_rm", "n_repsold01_e", "n_repsold01_h"} {
		putTest(t, filepath.Join(dir, name+".tga"), string(pixel))
	}
	return map[string]string{"redrob": dir}
}

func TestPortraitProfilesSurviveRestartAndReset(t *testing.T) {
	setup, o := testInstaller(t)
	record := installTest(t, setup, o)
	s, err := loadSession(setup.root, record)
	testOK(t, err)
	in := portraitInputs(t)
	testOK(t, s.buildModels(in, characters.Options{FacialAnimation: true}, nil))
	s, err = loadSession(setup.root, record)
	testOK(t, err)
	want := portraitPlan{pack: filepath.Join(s.root, localPack), head: true, uniform: true, maps: 4}
	if p := s.portraitPlan(); p != want || p.description() == "" {
		t.Fatalf("incorrect comparison %+v", p)
	}
	host := filepath.Join(s.root, localPack, "models", "n_traskh.toml")
	if !strings.Contains(readTest(t, host), "coarticulation = true") || s.p.ModelFiles["models/n_traskh.toml"] == "" {
		t.Fatal("profile is missing from inventory")
	}
	if !strings.Contains(modelResult(false, true, s.p.ModelFiles), "1") {
		t.Fatal("missing confirmation")
	}
	testOK(t, s.verifyModels())
	testOK(t, s.changeModels(in, nil))
	missingTest(t, host)
	if p := s.portraitPlan(); p != want {
		t.Fatal(p)
	}
	s.p.Characters = false
	if p := s.portraitPlan(); p != (portraitPlan{}) {
		t.Fatal("disabled pack selected", p)
	}
	if _, err := s.comparePortrait(context.Background(), nil); err == nil {
		t.Fatal("identical comparison accepted")
	}
	missingTest(t, filepath.Join(s.root, "User", "Comparisons"))
	testOK(t, s.changeModels(nil, nil))
	missingTest(t, filepath.Join(s.root, localPack))
}

func TestCrewModelResult(t *testing.T) {
	files := map[string]string{
		"Override/p_joleeh.mdl": "m", "Override/p_joleeh.mdx": "x",
		"Override/p_missionbb.mdl": "m", "Override/p_missionbb.mdx": "x",
		"Override/p_candh.mdl": "m", "other/p_candh.mdx": "x",
		"Override/p_juhanih01.tpc": "skin",
	}
	if got := modelResult(false, true, files); got != "Подключено моделей — 2." {
		t.Fatal(got)
	}
	files["models/p_carthh.toml"] = "profile"
	files["Override/p_carthh01_slp.tga"] = "mask"
	if got := modelResult(false, true, files); got != "Подключено моделей — 2. Масок — 1. Профилей мимики — 1." {
		t.Fatal(got)
	}
}

func TestPortraitSourceSelection(t *testing.T) {
	setup, o := testInstaller(t)
	o.Inputs = portraitInputs(t)
	record := installTest(t, setup, o)
	s, err := loadSession(setup.root, record)
	testOK(t, err)
	s.p.Geometry = false
	if p := s.portraitPlan(); p.pack != filepath.Join(s.root, modelDir) || !p.uniform || !p.head || p.maps != 4 {
		t.Fatalf("setup import not found %+v", p)
	}
	s.p.LocalModels = true
	s.p.ModelFiles = map[string]string{"Override/n_repsold_f01.tga": "f", "Override/p_carthh.mdl": "m", "models/n_traskh.toml": "t"}
	if p := s.portraitPlan(); p != (portraitPlan{}) {
		t.Fatal("unrelated inputs selected", p)
	}
	s.p.Geometry = true
	s.base.Enhanced = true
	if p := s.portraitPlan(); p != (portraitPlan{geometry: true}) {
		t.Fatal(p)
	}
	s.base.Enhanced = false
	if s.portraitPlan().geometry {
		t.Fatal("stock KJK cannot smooth models")
	}
}

func TestTraskComparisonPausesOnlyForStagedMeshes(t *testing.T) {
	s := session{base: installation{Enhanced: true}}
	s.p.Characters, s.p.LocalModels, s.p.Geometry = true, true, true
	s.p.ModelFiles = map[string]string{"Override/p_carthh.mdl": "m", "Override/n_repsold01.tga": "t"}
	for _, people := range []bool{false, true} {
		s.p.Detail.People = people
		if p := s.portraitPlan(); !p.uniform || p.geometry == people || p.people != people {
			t.Fatal("unrelated replacement changed an isolated comparison", p)
		}
		for _, name := range []string{"Override/N_TraskH.mdl", "Override/n_repsold.mdl"} {
			s.p.ModelFiles[name] = "m"
			if p := s.portraitPlan(); p.geometry || p.people || !p.uniform {
				t.Fatal("staged replacement would be smoothed", p)
			}
			delete(s.p.ModelFiles, name)
		}
	}
}

func TestCarthSourceSelection(t *testing.T) {
	s := session{root: t.TempDir(), base: installation{Enhanced: true, Models: true, Files: map[string]string{}}}
	s.p.Geometry, s.p.Detail.People, s.p.Portraits = true, true, true
	prefix := strings.TrimPrefix(modelDir, "App/") + "/Override/"
	for _, name := range []string{"p_carthh.mdl", "p_carthh.mdx", "p_carthh01.tpc"} {
		s.base.Files[prefix+name] = "test"
	}
	if s.carthPlan().available() {
		t.Fatal("disabled models must not select Carth")
	}
	s.p.Characters = true
	if got := s.carthPlan(); got != (portraitPlan{pack: filepath.Join(s.root, modelDir)}) {
		t.Fatal("expected only the head from setup", got)
	}
	s.p.LocalModels = true
	s.p.ModelFiles = map[string]string{"Override/p_carthh.mdl": "m", "Override/p_carthh.mdx": "x", "Other/p_carthh01.tga": "t"}
	if s.carthPlan().available() {
		t.Fatal("merged unrelated sources or fell back to the installation")
	}
	s.p.ModelFiles["Override/p_carthh01.tga"] = "t"
	if got := s.carthPlan(); got != (portraitPlan{pack: filepath.Join(s.root, localPack)}) {
		t.Fatal("local head must take priority", got)
	}
	if p := s.portraitPlan(); p.pack != "" || p.head || p.uniform {
		t.Fatal("Carth selected a Trask pack", p)
	}
	if !s.p.Geometry || !s.p.Detail.People || !s.p.Portraits {
		t.Fatal("comparison changed in-game settings")
	}
}

func TestCarthHairComparisonPlan(t *testing.T) {
	s := session{root: t.TempDir()}
	checkHair := func() {
		t.Helper()
		p, err := s.portraitComparisonPlan(compare.CarthHair, compare.NoUniform)
		if !s.base.Enhanced {
			if err == nil || p.available() {
				t.Fatalf("stock engine offered a hair comparison: %+v, %v", p, err)
			}
			return
		}
		if err != nil || p != (portraitPlan{materials: true}) {
			t.Fatalf("expected only the built-in hair material: %+v, %v", p, err)
		}
	}
	checkHair()
	s.base.Enhanced = true
	checkHair()
	if _, err := s.portraitComparisonPlan(compare.Carth, compare.NoUniform); err == nil {
		t.Fatal("hair comparison unlocked a missing external head")
	}
	s.p.Characters, s.p.LocalModels = true, true
	s.p.Geometry, s.p.Detail.People = true, true
	s.p.ModelFiles = map[string]string{
		"Override/p_carthh.mdl": "m", "Override/p_carthh.mdx": "x", "Override/p_carthh01.tga": "t",
	}
	checkHair()
	external, err := s.portraitComparisonPlan(compare.Carth, compare.NoUniform)
	if err != nil || external != (portraitPlan{pack: filepath.Join(s.root, localPack)}) {
		t.Fatalf("external head comparison changed: %+v, %v", external, err)
	}
	if s.p.Portraits || !s.p.Geometry || !s.p.Detail.People {
		t.Fatal("comparison changed in-game settings")
	}
}

func TestPortraitPeopleSelection(t *testing.T) {
	s := session{base: installation{Enhanced: true}}
	s.p.Detail = modelDetail{Armor: true, Weapons: true, Droids: true}
	if p := s.portraitPlan(); p.available() {
		t.Fatal("unrelated groups enabled a Trask comparison", p)
	}
	s.p.Detail.People = true
	for _, geometry := range []bool{false, true} {
		s.p.Geometry = geometry
		before := s.p.Detail
		p := s.portraitPlan()
		if p != (portraitPlan{people: true}) || !p.available() ||
			!strings.Contains(p.description(), "Персонажи и одежда") || strings.Contains(p.description(), "сглаживание") {
			t.Fatalf("unexpected people-only comparison %+v", p)
		}
		if s.p.Detail != before || s.p.Geometry != geometry {
			t.Fatal("comparison changed the in-game detail selection")
		}
	}
	s.base.Enhanced = false
	if p := s.portraitPlan(); p.available() {
		t.Fatal("stock KJK cannot refine models", p)
	}
	s.base.Enhanced = true
	s.p.Detail.People = false
	if p := s.portraitPlan(); p != (portraitPlan{geometry: true}) {
		t.Fatal("original smoothing setting was lost", p)
	}
}

func TestPortraitMaterials(t *testing.T) {
	setup, o := testInstaller(t)
	record := installTest(t, setup, o)
	s, err := loadSession(setup.root, record)
	testOK(t, err)
	t.Setenv("KJK_SPIRE_PORTRAITS", "old")
	require := func(want bool) {
		t.Helper()
		cmd := s.command(context.Background(), "--game", "k1")
		var value string
		for _, param := range cmd.Env {
			if strings.HasPrefix(strings.ToUpper(param), "KJK_SPIRE_PORTRAITS=") {
				value += param
			}
		}
		expected := "KJK_SPIRE_PORTRAITS=off"
		if want {
			expected = "KJK_SPIRE_PORTRAITS=on"
		}
		if value != expected || s.portraitPlan().materials != want {
			t.Fatalf("effective materials = %q, want %q; %+v", value, expected, s.portraitPlan())
		}
	}
	require(false)
	s.p.Geometry = false
	s.setPortraits(true)
	require(true)
	plan := s.portraitPlan()
	if !plan.available() || plan.pack != "" || plan.geometry || !strings.Contains(plan.description(), "материалы") {
		t.Fatalf("materials alone did not enable comparison: %+v", plan)
	}
	testOK(t, s.store(""))
	s, err = loadSession(setup.root, record)
	testOK(t, err)
	require(true)
	s.settings["display.lighting"] = "baked"
	s.setPBR(false)
	require(false)
	s.setPBR(true)
	require(false)
	s.setPBR(false)
	s.setPortraits(true)
	require(true)
	if s.settings["display.lighting"] != "baked" || s.settings["display.pbr"] != "true" || s.settings["display.preset"] != "custom" {
		t.Fatal("lightmaps were lost")
	}
	s.settings["display.lighting"] = "classic"
	require(false)
	testOK(t, s.store(""))
	s, err = loadSession(setup.root, record)
	testOK(t, err)
	require(false)
	if s.p.Portraits || s.settings["display.lighting"] != "classic" {
		t.Fatal("changed user lighting")
	}
	s.setPortraits(true)
	require(true)
	s.settings["display.pbr"] = "false"
	require(false)
	s.base.Enhanced = false
	s.setPortraits(true)
	require(false)
	if s.p.Portraits || s.settings["display.pbr"] != "false" {
		t.Fatal("stock player accepted portrait feature")
	}
	s.settings["display.pbr"] = "true"
	s.p.Portraits = true
	require(false)
}

func TestPortraitMaskSelection(t *testing.T) {
	s := session{root: t.TempDir(), base: installation{Enhanced: true}, p: preferences{Characters: true, LocalModels: true,
		ModelFiles: map[string]string{"Override/N_TraskH.TGA": "texture", "Override/N_TraskH_SLP.TGA": "mask", "Override/n_repsold01_slp.tga": "unsupported"},
	}, settings: map[string]string{"display.pbr": "true", "display.lighting": "enhanced"}}
	p := s.portraitPlan()
	if !p.mask || p.maps != 1 || !p.head || p.materials {
		t.Fatalf("mask must not automatically enable materials %+v", p)
	}
	s.setPortraits(true)
	if p := s.portraitPlan(); !p.mask || !p.materials || p.maps != 1 {
		t.Fatal(p)
	}
}

func TestModelResultCountsInstalledMasks(t *testing.T) {
	files := map[string]string{
		"Override/p_carthh01_slp.tga": "a",
		"Override/n_traskh_slp.tga":   "b",
		"Override/pmha01_slp (1).tga": "c",
		"Override/n_traskh.tga":       "d",
		"models/n_traskh.toml":        "e",
	}
	if got := modelResult(false, true, files); !strings.Contains(got, "Масок — 2") || !strings.Contains(got, "мимики — 1") {
		t.Fatal(got)
	}
	if got := modelResult(false, false, nil); !strings.Contains(got, "Масок — 0") {
		t.Fatal(got)
	}
}

func TestStockCarthAndMaskedFill(t *testing.T) {
	s := session{root: t.TempDir(), edgeSupport: true, base: installation{Enhanced: true}, settings: map[string]string{
		"display.lighting": "enhanced", "display.pbr": "true", "display.dark_room_light": "0.35",
	}}
	s.p.Portraits, s.p.FaceFill = true, true
	if !s.allowStockCarth() || s.shaders().Masked {
		t.Fatal("default")
	}
	s.p.MaskFill = true
	if !s.shaders().Masked {
		t.Fatal("missing explicit mask lighting")
	}
	s.p.K1R = true
	if s.allowStockCarth() {
		t.Fatal("K1R is a separate installation")
	}
	s.p.K1R, s.p.Russian, s.p.UseOverride = false, true, true
	if s.allowStockCarth() {
		t.Fatal("external Override")
	}
	s.p.UseOverride = false
	s.p.LocalModels, s.p.Characters = true, true
	s.p.ModelFiles = map[string]string{"Override/p_carthbb01.tga": "body"}
	if !s.allowStockCarth() {
		t.Fatal("body blocked the head")
	}
	s.p.ModelFiles["Override/P_CarthH01.tpc"] = "head"
	if s.allowStockCarth() {
		t.Fatal("local head")
	}
	s.p.LocalModels = false
	s.base.Models = true
	s.base.Files = map[string]string{strings.TrimPrefix(modelDir, "App/") + "/Override/p_carthh.mdl": "model"}
	if s.allowStockCarth() {
		t.Fatal("installed head")
	}
	s.p.Characters = false
	if !s.allowStockCarth() {
		t.Fatal("disabled models")
	}
	s.p.FaceFill = false
	if s.shaders().Masked || !s.p.MaskFill {
		t.Fatal("depends on face lighting")
	}
	s.p.FaceFill, s.p.Portraits = true, false
	if s.allowStockCarth() || s.shaders().Masked || !s.p.MaskFill {
		t.Fatal("depends on portraits")
	}
}

func TestTraskHairSessionLayersAndReport(t *testing.T) {
	s := session{root: t.TempDir(), base: installation{Enhanced: true}, settings: map[string]string{
		"display.lighting": "enhanced", "display.pbr": "true",
	}}
	_, err := mods.AddTraskHair(s.root)
	testOK(t, err)
	_, err = mods.AddSithPlate(s.root)
	testOK(t, err)
	const on = "Маска Траска включена для исходной головы K1."
	const paused = "Маска Траска на паузе. Она рассчитана на исходную голову"
	const lighting = "Маска Траска на паузе. Включите «Кожа, глаза и волосы», Enhanced и PBR."
	check := stockLayerCheck(t, &s, mods.TraskHairID, "Маска Траска", on)
	check(lighting, true)
	s.p.Portraits = true
	check(on, true)
	s.settings["display.pbr"] = "false"
	check(lighting, false)
	s.settings["display.pbr"], s.settings["display.lighting"] = "true", "classic"
	check(lighting, false)
	s.settings["display.lighting"] = "baked"
	check(on, true)
	s.p.K1R = true
	check(paused, false)
	s.p.K1R, s.p.Russian, s.p.UseOverride = false, true, true
	check(paused, false)
	s.p.UseOverride = false
	check(on, true)

	s.p.Characters, s.p.LocalModels = true, true
	s.p.ModelFiles = map[string]string{"Override/N_RepSold01.tga": "uniform"}
	putTest(t, filepath.Join(s.root, localPack, "Override/N_RepSold01.tga"), "fixture")
	check(on, true)
	s.p.ModelFiles["Override/N_TraskH_SLP.TGA"] = "mask"
	putTest(t, filepath.Join(s.root, localPack, "Override/N_TraskH_SLP.TGA"), "fixture")
	check(paused, true)
	s.p.LocalModels, s.base.Models = false, true
	s.base.Files = map[string]string{strings.TrimPrefix(modelDir, "App/") + "/override/N_TraskH.mdl": "head"}
	putTest(t, filepath.Join(s.root, modelDir, "override/N_TraskH.mdl"), "fixture")
	check(paused, true)
	s.p.Characters = false
	check(on, true)

	replacement := importTextureReplacement(t, s.root, "N_TraskH.tga")
	check(paused, true)
	testOK(t, mods.SetEnabled(s.root, replacement.ID, false))
	check(on, true)
	testOK(t, mods.SetEnabled(s.root, mods.TraskHairID, false))
	check("", true)
}

func TestPFHC01SessionLayersAndReport(t *testing.T) {
	s := session{root: t.TempDir(), base: installation{Enhanced: true}, settings: map[string]string{
		"display.lighting": "enhanced", "display.pbr": "true",
	}}
	_, err := mods.AddPFHC01(s.root)
	testOK(t, err)
	_, err = mods.AddCarthHair(s.root)
	testOK(t, err)
	const on = "Материал PFHC01 включён для исходной головы K1."
	const paused = "Материал PFHC01 на паузе. Нужны исходная голова и все варианты её текстуры"
	const lighting = "Материал PFHC01 на паузе. Включите «Кожа, глаза и волосы», Enhanced и PBR."
	check := func(status string, carth bool) {
		t.Helper()
		extra, err := s.addonLayers()
		testOK(t, err)
		report, err := s.overlapReport(context.Background())
		testOK(t, err)
		if strings.Contains(extra, mods.PFHC01ID) != (status == on) ||
			strings.Contains(extra, mods.CarthHairID) != carth || strings.Contains(report, "Маска Карта включена") != carth ||
			!strings.Contains(report, status) || (status == "" && strings.Contains(report, "Материал PFHC01")) {
			t.Fatalf("want %q, Carth=%v, got %s\n%s", status, carth, extra, report)
		}
	}
	check(lighting, false)
	s.p.Portraits = true
	check(on, true)
	s.settings["display.pbr"] = "false"
	check(lighting, false)
	s.settings["display.pbr"], s.settings["display.lighting"] = "true", "classic"
	check(lighting, false)
	s.settings["display.lighting"], s.base.Enhanced = "baked", false
	check(lighting, false)
	s.base.Enhanced = true
	s.p.K1R = true
	check(paused, false)
	s.p.K1R, s.p.Russian, s.p.UseOverride = false, true, true
	check(paused, false)
	s.p.UseOverride = false
	check(on, true)

	s.p.LocalModels, s.p.Characters = true, true
	s.p.ModelFiles = map[string]string{
		"oVeRrIdE/PFHC02.mdl": "other head", "oVeRrIdE/PMHC01d.tga": "other texture",
		"Other/PFHC01.mdl": "outside Override",
	}
	putTest(t, filepath.Join(s.root, localPack, "oVeRrIdE/PFHC02.mdl"), "fixture")
	check(on, true)
	for _, name := range []string{"PFHC01.MDL", "pfhc01.mdx", "PFHC01.tpc", "pfhc01d1.tga",
		"PFHC01D2.tga", "pfhc01d3.tga", "pfhc01d.tga", "pfhc01d3_slp.tga", "PFHC01_N.TGA"} {
		s.p.ModelFiles["oVeRrIdE/"+name] = "replacement"
		if s.allowStockPFHC01() || !s.allowStockCarth() {
			t.Fatalf("incorrect local replacement check for %s", name)
		}
		delete(s.p.ModelFiles, "oVeRrIdE/"+name)
	}
	for path, blocks := range map[string]bool{
		"Models/PFHC01.glb": true, "models/pfhc01.kjkmdl.toml": true, "textures/PFHC01d2.png": true,
		"models/old/pfhc01.glb": false, "Textures/PFHC01.txi": false, "other/PFHC01.png": false,
	} {
		s.p.ModelFiles[path] = "source"
		if s.allowStockPFHC01() == blocks || !s.allowStockCarth() {
			t.Fatalf("incorrect source mapping for %s", path)
		}
		delete(s.p.ModelFiles, path)
	}
	s.p.ModelFiles["oVeRrIdE/P_CarthH.mdl"] = "Carth"
	putTest(t, filepath.Join(s.root, localPack, "oVeRrIdE/P_CarthH.mdl"), "fixture")
	check(on, false)
	s.p.LocalModels, s.base.Models = false, true
	s.base.Files = map[string]string{strings.TrimPrefix(modelDir, "App/") + "/override/PFHC01.mdl": "model"}
	putTest(t, filepath.Join(s.root, modelDir, "override/PFHC01.mdl"), "fixture")
	check(paused, true)
	s.p.Characters = false
	check(on, true)
	replacement := importTextureReplacement(t, s.root, "PFHC01D2.tga")
	check(paused, true)
	testOK(t, mods.SetEnabled(s.root, replacement.ID, false))
	check(on, true)
	testOK(t, mods.SetEnabled(s.root, mods.PFHC01ID, false))
	check("", true)
}

func TestIndependentPlayerMaterials(t *testing.T) {
	s := session{root: t.TempDir(), base: installation{Enhanced: true}, settings: map[string]string{
		"display.lighting": "enhanced", "display.pbr": "true",
	}}
	_, err := mods.AddPFHC01(s.root)
	testOK(t, err)
	_, err = mods.AddPMHB05(s.root)
	testOK(t, err)
	_, err = mods.AddPFHA01(s.root)
	testOK(t, err)
	check := func(male, female, fringe bool) {
		t.Helper()
		layers, err := s.addonLayers()
		testOK(t, err)
		status, err := s.overlapReport(context.Background())
		testOK(t, err)
		if strings.Contains(layers, mods.PMHB05ID) != male || strings.Contains(layers, mods.PFHC01ID) != female ||
			strings.Contains(layers, mods.PFHA01ID) != fringe ||
			strings.Contains(status, "Материал PFHA01 включён") != fringe ||
			strings.Contains(status, "Материал PMHB05 включён") != male ||
			strings.Contains(status, "Материал PFHC01 включён") != female {
			t.Fatalf("materials %v %v %v, got %s\n%s", male, female, fringe, layers, status)
		}
	}
	check(false, false, false)
	s.p.Portraits = true
	check(true, true, true)
	s.p.K1R = true
	check(false, false, false)
	s.p.K1R, s.p.Russian, s.p.UseOverride = false, true, true
	check(false, false, false)
	s.p.UseOverride = false
	check(true, true, true)
	item := importTextureReplacement(t, s.root, "PFHA01D2.tga")
	check(true, true, false)
	testOK(t, mods.Remove(s.root, item.ID))
	check(true, true, true)
	s.p.Characters, s.p.LocalModels = true, true
	s.p.ModelFiles = map[string]string{"models/PFHA01.glb": "mod"}
	putTest(t, filepath.Join(s.root, localPack, "models/PFHA01.glb"), "fixture")
	check(true, true, false)
	s.p.Characters, s.p.LocalModels = false, false
	item = importTextureReplacement(t, s.root, "pmhb05d3.tga")
	check(false, true, true)
	testOK(t, mods.SetEnabled(s.root, item.ID, false))
	check(true, true, true)
	testOK(t, mods.SetEnabled(s.root, mods.PFHC01ID, false))
	check(true, false, true)
	testOK(t, mods.SetEnabled(s.root, mods.PMHB05ID, false))
	check(false, false, true)
	testOK(t, mods.SetEnabled(s.root, mods.PFHA01ID, false))
	check(false, false, false)
}

func TestRepublicTrimWithStockAndCustomModels(t *testing.T) {
	s := session{root: t.TempDir(), base: installation{Enhanced: true}, settings: map[string]string{
		"display.lighting": "enhanced", "display.pbr": "true",
	}}
	if !s.allowStockUniform() || s.allowStockCarth() {
		t.Fatal("material maps must be independent of portrait presets")
	}
	s.p.Portraits, s.p.LocalModels, s.p.Characters = true, true, true
	s.p.ModelFiles = map[string]string{"Override/N_RepSold01_RM.tga": "other"}
	if s.allowStockUniform() || !s.allowStockCarth() {
		t.Fatal("local uniform must leave the head alone")
	}
	s.p.LocalModels, s.base.Models = false, true
	s.base.Files = map[string]string{strings.TrimPrefix(modelDir, "App/") + "/Override/N_RepSold.mdx": "model"}
	if s.allowStockUniform() {
		t.Fatal("bundled model")
	}
	s.p.Characters = false
	if !s.allowStockUniform() {
		t.Fatal("disabled models")
	}
	s.p.Russian, s.p.UseOverride = true, true
	if s.allowStockUniform() {
		t.Fatal("external Override")
	}
	s.p.UseOverride = false
	if !s.allowStockUniform() {
		t.Fatal("language alone is not a replacement")
	}
	_, err := mods.AddCarthHair(s.root)
	testOK(t, err)
	_, err = mods.AddRepublicTrim(s.root)
	testOK(t, err)
	check := func(counts, head, trim string) {
		t.Helper()
		report, err := s.overlapReport(context.Background())
		if err != nil || !strings.Contains(report, counts) || !strings.Contains(report, head) || !strings.Contains(report, trim) {
			t.Fatal(report, err)
		}
	}
	check("дополнений — 2. На паузе — 0.", "Маска Карта включена", "Отделка формы включена")
	s.p.K1R = true
	if s.allowStockUniform() {
		t.Fatal("K1R")
	}
	check("дополнений — 0. На паузе — 2.", "Маска Карта на паузе", "Отделка формы на паузе")
	s.p.K1R = false
	s.setPBR(false)
	if s.allowStockUniform() {
		t.Fatal("PBR disabled")
	}
	check("дополнений — 0. На паузе — 2.", "Маска Карта на паузе", "Нужны улучшенное освещение и PBR")
	testOK(t, mods.SetEnabled(s.root, mods.RepublicTrimID, false))
	report, err := s.overlapReport(context.Background())
	if err != nil || strings.Contains(report, "Отделка формы") || !strings.Contains(report, "дополнений — 0. На паузе — 1.") {
		t.Fatal(report, err)
	}
}

func TestSithPlateWithStockAndCustomModels(t *testing.T) {
	s := session{root: t.TempDir(), base: installation{Enhanced: true}, settings: map[string]string{
		"display.lighting": "enhanced", "display.pbr": "true",
	}}
	_, err := mods.AddSithPlate(s.root)
	testOK(t, err)
	status := func(active bool, part string) {
		t.Helper()
		report, err := s.overlapReport(context.Background())
		if err != nil || !strings.Contains(report, part) || s.allowStockArmor() != active {
			t.Fatal(report, err)
		}
	}
	const on = "Броня ситхов включена"
	const paused = "Броня ситхов на паузе"
	status(true, on)
	s.p.LocalModels, s.p.Characters = true, true
	s.p.ModelFiles = map[string]string{"Override/N_SithSoldier03.tga": "replacement"}
	if s.allowStockArmor() || !s.allowStockUniform() {
		t.Fatal("unexpected armour conflict")
	}
	s.p.ModelFiles = map[string]string{"Override/N_SithSoldier02.tga": "replacement"}
	if !s.allowStockArmor() {
		t.Fatal("second variant suppressed third")
	}
	s.p.LocalModels, s.p.Characters = false, false
	s.p.Russian, s.p.UseOverride = true, true
	status(false, paused)
	s.p.UseOverride = false
	status(true, on)
	s.p.K1R = true
	status(false, paused)
	s.p.K1R = false
	s.setPBR(false)
	status(false, "Нужны улучшенное освещение и PBR")
	testOK(t, mods.SetEnabled(s.root, mods.SithPlateID, false))
	report, err := s.overlapReport(context.Background())
	if err != nil || strings.Contains(report, "Броня ситхов") {
		t.Fatal(report, err)
	}
}

// Compare the runtime layer list and report while an independent material
// is also enabled. A replacement must suppress only the matching layer.
func stockLayerCheck(t *testing.T, s *session, id, title, on string) func(string, bool) {
	t.Helper()
	return func(status string, armor bool) {
		t.Helper()
		extra, err := s.addonLayers()
		testOK(t, err)
		report, err := s.overlapReport(context.Background())
		testOK(t, err)
		if strings.Contains(extra, id) != (status == on) ||
			strings.Contains(extra, mods.SithPlateID) != armor || strings.Contains(report, "Броня ситхов включена") != armor ||
			!strings.Contains(report, status) || (status == "" && strings.Contains(report, title)) {
			t.Fatalf("want %q, armor=%v, got %s\n%s", status, armor, extra, report)
		}
	}
}

func checkStockPBRModes(t *testing.T, s *session, check func(string, bool), on, paused, lighting string) {
	t.Helper()
	check(on, true) // Portraits are optional for material maps.
	s.p.K1R = true
	check(paused, false)
	s.p.K1R, s.p.Russian, s.p.UseOverride = false, true, true
	check(paused, false)
	s.p.UseOverride = false
	check(on, true)
	s.settings["display.lighting"] = "classic"
	check(lighting, false)
	s.settings["display.lighting"] = "baked"
	s.setPBR(false)
	check(lighting, false)
	s.setPBR(true)
	s.base.Enhanced = false
	check(lighting, false)
	s.base.Enhanced = true
	check(on, true)
}

func TestWarDroidSessionLayersAndReport(t *testing.T) {
	s := session{root: t.TempDir(), base: installation{Enhanced: true}, settings: map[string]string{
		"display.lighting": "enhanced", "display.pbr": "true",
	}}
	_, err := mods.AddWarDroid(s.root)
	testOK(t, err)
	_, err = mods.AddSithPlate(s.root)
	testOK(t, err)
	const on = "Покрытие боевого дроида включено"
	const paused = "Покрытие боевого дроида на паузе. Нужна исходная модель с текстурой 04"
	const lighting = "Покрытие боевого дроида на паузе. Нужны улучшенное освещение и PBR"
	check := stockLayerCheck(t, &s, mods.WarDroidID, "Покрытие боевого дроида", on)
	checkStockPBRModes(t, &s, check, on, paused, lighting)

	s.p.LocalModels, s.p.Characters = true, true
	s.p.ModelFiles = map[string]string{"Override/C_DrdWar04_RM.TGA": "replacement"}
	putTest(t, filepath.Join(s.root, localPack, "Override/C_DrdWar04_RM.TGA"), "fixture")
	check(paused, true)
	s.p.LocalModels, s.base.Models = false, true
	s.base.Files = map[string]string{strings.TrimPrefix(modelDir, "App/") + "/Override/C_DrdWar.mdx": "model"}
	putTest(t, filepath.Join(s.root, modelDir, "Override/C_DrdWar.mdx"), "fixture")
	check(paused, true)
	s.p.Characters = false
	check(on, true)

	// A separate add-on is checked by mods, outside the character inventory.
	replacement := importTextureReplacement(t, s.root, "C_DrdWar04.tga")
	check(paused, true)
	testOK(t, mods.SetEnabled(s.root, replacement.ID, false))
	check(on, true)
	testOK(t, mods.SetEnabled(s.root, mods.WarDroidID, false))
	check("", true)
}

func TestBastilaSuitSessionLayersAndReport(t *testing.T) {
	s := session{root: t.TempDir(), base: installation{Enhanced: true}, settings: map[string]string{
		"display.lighting": "enhanced", "display.pbr": "true",
	}}
	_, err := mods.AddBastilaSuit(s.root)
	testOK(t, err)
	_, err = mods.AddSithPlate(s.root)
	testOK(t, err)
	const on = "Отделка костюма Бастилы включена"
	const paused = "Отделка костюма Бастилы на паузе. Нужен исходный костюм с текстурой 01"
	const lighting = "Отделка костюма Бастилы на паузе. Нужны улучшенное освещение и PBR"
	check := stockLayerCheck(t, &s, mods.BastilaSuitID, "Отделка костюма Бастилы", on)
	checkStockPBRModes(t, &s, check, on, paused, lighting)

	s.p.LocalModels, s.p.Characters = true, true
	s.p.ModelFiles = map[string]string{"Override/P_BastilaH.mdl": "head"}
	putTest(t, filepath.Join(s.root, localPack, "Override/P_BastilaH.mdl"), "fixture")
	check(on, true)
	for _, name := range []string{"Override/P_BastilaBB01_N.TGA", "Override/p_bastilabb01_rm.tga"} {
		s.p.ModelFiles = map[string]string{name: "replacement"}
		putTest(t, filepath.Join(s.root, localPack, name), "fixture")
		check(paused, true)
	}
	s.p.LocalModels, s.base.Models = false, true
	s.base.Files = map[string]string{strings.TrimPrefix(modelDir, "App/") + "/Override/P_BastilaBB.mdl": "model"}
	putTest(t, filepath.Join(s.root, modelDir, "Override/P_BastilaBB.mdl"), "fixture")
	check(paused, true)
	s.p.Characters = false
	check(on, true)
	replacement := importTextureReplacement(t, s.root, "P_BastilaBB01.tga")
	check(paused, true)
	testOK(t, mods.SetEnabled(s.root, replacement.ID, false))
	check(on, true)
	testOK(t, mods.SetEnabled(s.root, mods.BastilaSuitID, false))
	check("", true)
}

func TestBlasterRifleSessionLayersAndReport(t *testing.T) {
	s := session{root: t.TempDir(), base: installation{Enhanced: true}, settings: map[string]string{
		"display.lighting": "enhanced", "display.pbr": "true",
	}}
	_, err := mods.AddBlasterRifle(s.root)
	testOK(t, err)
	_, err = mods.AddSithPlate(s.root)
	testOK(t, err)
	const on = "Отделка винтовки включена"
	const paused = "Отделка винтовки на паузе. Нужна исходная бластерная винтовка 001"
	const lighting = "Отделка винтовки на паузе. Нужны улучшенное освещение и PBR"
	check := stockLayerCheck(t, &s, mods.BlasterRifleID, "Отделка винтовки", on)
	checkStockPBRModes(t, &s, check, on, paused, lighting)

	s.p.LocalModels, s.p.Characters = true, true
	s.p.ModelFiles = map[string]string{"Override/w_blstrrfl_002.mdl": "another rifle"}
	putTest(t, filepath.Join(s.root, localPack, "Override/w_blstrrfl_002.mdl"), "fixture")
	check(on, true)
	for _, name := range []string{"Override/W_BlstrRfl_001_N.TGA", "Override/w_blstrrfl_001_rm.tga"} {
		s.p.ModelFiles = map[string]string{name: "replacement"}
		putTest(t, filepath.Join(s.root, localPack, name), "fixture")
		check(paused, true)
	}
	s.p.LocalModels, s.base.Models = false, true
	s.base.Files = map[string]string{strings.TrimPrefix(modelDir, "App/") + "/Override/W_BlstrRfl_001.mdl": "model"}
	putTest(t, filepath.Join(s.root, modelDir, "Override/W_BlstrRfl_001.mdl"), "fixture")
	check(paused, true)
	s.p.Characters = false
	check(on, true)
	replacement := importTextureReplacement(t, s.root, "W_BlstrRfl_001.tga")
	check(paused, true)
	testOK(t, mods.SetEnabled(s.root, replacement.ID, false))
	check(on, true)
	testOK(t, mods.SetEnabled(s.root, mods.BlasterRifleID, false))
	check("", true)
}

func importTextureReplacement(t *testing.T, root, texture string) mods.Entry {
	t.Helper()
	dir := t.TempDir()
	putTest(t, filepath.Join(dir, "mod.toml"), `[mod]
id="texture-replacement"
name="Texture Replacement"
version="1.0.0"
game="k1"
engine_api="0.4"
tier=1
[capabilities]
assets=true
`)
	pixel := []byte{0, 0, 2, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 1, 0, 24, 0, 16, 32, 64}
	putTest(t, filepath.Join(dir, "Override", texture), string(pixel))
	replacement, err := mods.Import(root, dir)
	testOK(t, err)
	return replacement
}

func TestHawkSessionLayersAndReport(t *testing.T) {
	s := session{root: t.TempDir(), base: installation{Enhanced: true}, settings: map[string]string{
		"display.lighting": "enhanced", "display.pbr": "false",
	}}
	_, err := mods.AddHawkPanels(s.root)
	testOK(t, err)
	_, err = mods.AddSithPlate(s.root)
	testOK(t, err)
	const on = "Подсветка приборов включена"
	const paused = "Подсветка приборов на паузе. Нужны исходные экраны и панели"
	const lighting = "Подсветка приборов на паузе. Нужно улучшенное освещение."
	check := stockLayerCheck(t, &s, mods.HawkID, "Подсветка приборов", on)
	check(on, false)
	s.settings["display.lighting"] = "classic"
	check(lighting, false)
	s.settings["display.lighting"] = "baked"
	check(on, false)
	s.base.Enhanced = false
	check(lighting, false)
	s.base.Enhanced = true
	s.p.K1R = true
	check(paused, false)
	s.p.K1R, s.p.Russian, s.p.UseOverride = false, true, true
	check(paused, false)
	s.p.UseOverride = false
	check(on, false)
	s.setPBR(true)
	check(on, true)
	if got := s.stockOptions(map[string]bool{mods.HawkID: true}); got != (mods.StockOptions{Hawk: true}) {
		t.Fatalf("queried disabled materials: %+v", got)
	}

	// Only the selected ship variant and active character inventory count.
	s.base.Files = map[string]string{
		"Mods/spire-light-full/Override/LEH_scre01_e.tga":   "replacement",
		"Variants/spire-light-lite/Override/LEH_scre04.tga": "unrelated",
	}
	for rel := range s.base.Files {
		putTest(t, filepath.Join(s.root, "App", rel), "fixture")
	}
	s.p.Ship, s.p.Preset = true, "balanced"
	check(paused, true)
	s.p.Preset = "lite"
	check(on, true)
	s.p.LocalModels, s.p.Characters = true, true
	for _, name := range []string{"Override/LEH_panel01.TPC", "Override/LEH_scre02_rm.tga"} {
		s.p.ModelFiles = map[string]string{name: "replacement"}
		putTest(t, filepath.Join(s.root, localPack, name), "fixture")
		check(paused, true)
	}
	s.p.Characters = false
	check(on, true)
	replacement := importTextureReplacement(t, s.root, "LEH_scre03.tga")
	check(paused, true)
	testOK(t, mods.SetEnabled(s.root, replacement.ID, false))
	check(on, true)
	testOK(t, mods.SetEnabled(s.root, mods.HawkID, false))
	check("", true)
}

func TestForgeSessionLayersAndReport(t *testing.T) {
	s := session{root: t.TempDir(), base: installation{Enhanced: true}, settings: map[string]string{
		"display.lighting": "enhanced", "display.pbr": "false",
	}}
	_, err := mods.AddForgeConsole(s.root)
	testOK(t, err)
	_, err = mods.AddHawkPanels(s.root)
	testOK(t, err)
	const on = "Подсветка Кузницы включена"
	const paused = "Подсветка Кузницы на паузе. Нужна исходная консоль"
	const lighting = "Подсветка Кузницы на паузе. Нужно улучшенное освещение."
	check := func(status string, hawk bool) {
		t.Helper()
		extra, err := s.addonLayers()
		testOK(t, err)
		report, err := s.overlapReport(context.Background())
		testOK(t, err)
		if strings.Contains(extra, mods.ForgeID) != (status == on) ||
			strings.Contains(extra, mods.HawkID) != hawk || strings.Contains(report, "Подсветка приборов включена") != hawk ||
			!strings.Contains(report, status) || (status == "" && strings.Contains(report, "Подсветка Кузницы")) {
			t.Fatalf("want %q, Hawk=%v, got %s\n%s", status, hawk, extra, report)
		}
	}
	check(on, true)
	s.settings["display.lighting"] = "classic"
	check(lighting, false)
	s.settings["display.lighting"] = "baked"
	check(on, true)
	s.base.Enhanced = false
	check(lighting, false)
	s.base.Enhanced = true
	s.p.K1R = true
	check(paused, false)
	s.p.K1R, s.p.Russian, s.p.UseOverride = false, true, true
	check(paused, false)
	s.p.UseOverride = false
	check(on, true)
	if got := s.stockOptions(map[string]bool{mods.ForgeID: true}); got != (mods.StockOptions{Forge: true}) {
		t.Fatalf("queried disabled materials: %+v", got)
	}

	// Each panel can be replaced without affecting the other one.
	s.base.Files = map[string]string{
		"Mods/spire-light-full/Override/M45AB_07E.mdl":      "console",
		"Variants/spire-light-lite/override/LEH_scre01.tga": "cockpit",
	}
	for rel := range s.base.Files {
		putTest(t, filepath.Join(s.root, "App", rel), "fixture")
	}
	s.p.Ship, s.p.Preset = true, "balanced"
	check(paused, true)
	s.p.Preset = "lite"
	check(on, false)
	s.p.Ship = false
	s.p.LocalModels, s.p.Characters = true, true
	s.p.ModelFiles = map[string]string{"Override/LSF_scre01_e.TGA": "emission"}
	putTest(t, filepath.Join(s.root, localPack, "Override/LSF_scre01_e.TGA"), "fixture")
	check(paused, true)
	s.p.Characters = false
	check(on, true)
	replacement := importTextureReplacement(t, s.root, "LSF_scre01.tga")
	check(paused, true)
	testOK(t, mods.SetEnabled(s.root, replacement.ID, false))
	check(on, true)
	testOK(t, mods.SetEnabled(s.root, mods.ForgeID, false))
	check("", true)
}

func TestCarthHairConflictReport(t *testing.T) {
	s := session{root: t.TempDir(), base: installation{Enhanced: true}, settings: map[string]string{
		"display.lighting": "enhanced", "display.pbr": "true",
	}}
	_, err := mods.AddCarthHair(s.root)
	if err != nil {
		t.Fatal(err)
	}
	checkReport := func(want string) {
		t.Helper()
		report, err := s.overlapReport(context.Background())
		if err != nil || !strings.Contains(report, want) {
			t.Fatal(report, err)
		}
	}
	checkReport("Включите «Кожа, глаза и волосы»")
	s.p.Portraits = true
	checkReport("Маска Карта включена")
	s.p.K1R = true
	checkReport("Маска Карта на паузе")
	if err := mods.SetEnabled(s.root, mods.CarthHairID, false); err != nil {
		t.Fatal(err)
	}
	report, err := s.overlapReport(context.Background())
	if err != nil || strings.Contains(report, "Маска Карта") {
		t.Fatal(report, err)
	}
}
