package main

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"spirelight/mods"
)

func TestStockPlanForActiveGraphics(t *testing.T) {
	s := session{root: t.TempDir(), base: installation{Enhanced: true}, settings: map[string]string{
		"display.lighting": "classic", "display.pbr": "false",
	}}
	ctx := context.Background()
	check := func(count int, hint string) stockPlan {
		t.Helper()
		plan, err := s.planStock(ctx)
		testOK(t, err)
		if len(plan.ids) != count || !strings.Contains(plan.message(), hint) {
			t.Fatal(plan, plan.message())
		}
		for _, id := range plan.ids {
			if materialTitles[id] == "" || strings.Count(plan.message(), materialTitles[id]) != 1 {
				t.Fatal(id, plan.message())
			}
		}
		return plan
	}
	check(0, "освещение")
	s.settings["display.lighting"] = "enhanced"
	panels := check(2, "PBR")
	if !slices.Equal(panels.ids, []string{mods.HawkID, mods.ForgeID}) {
		t.Fatal(panels)
	}
	s.settings["display.pbr"] = "true"
	check(7, "Кожа, глаза и волосы")
	s.p.Portraits = true
	full := check(12, "Героиня PFHA01")
	if i := slices.Index(full.ids, mods.CarthHairID); i < 0 || i+1 >= len(full.ids) || full.ids[i+1] != mods.TraskHairID {
		t.Fatal(full.ids)
	}
	s.p.Characters, s.p.LocalModels = true, true
	s.p.ModelFiles = map[string]string{"models/PMHB05.glb": "mod", "textures/PFHC01d1.png": "mod"}
	plan := check(10, "заменены")
	if slices.Contains(plan.ids, mods.PMHB05ID) || slices.Contains(plan.ids, mods.PFHC01ID) {
		t.Fatal(plan)
	}
	s.p.ModelFiles["Override/N_TraskH_slp.tga"] = "mod"
	plan = check(9, "заменены")
	if slices.Contains(plan.ids, mods.TraskHairID) || !slices.Contains(plan.ids, mods.CarthHairID) {
		t.Fatal(plan)
	}
	s.p.K1R = true
	check(0, "K1R")
	s.p.K1R, s.p.Russian, s.p.UseOverride = false, true, true
	check(0, "Override")
	s.p.UseOverride = false
	check(9, "заменены")
	rows, err := mods.List(s.root)
	testOK(t, err)
	if len(rows) > 0 {
		t.Fatal("preview wrote the catalog", rows)
	}
	cancelled, stop := context.WithCancel(ctx)
	stop()
	if _, err := s.planStock(cancelled); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestStockPlanOnlyInstallsPreviewedMaterials(t *testing.T) {
	s := session{root: t.TempDir(), base: installation{Enhanced: true}, settings: map[string]string{
		"display.lighting": "baked", "display.pbr": "false",
	}}
	ctx := context.Background()
	plan, err := s.planStock(ctx)
	testOK(t, err)
	s.settings["display.pbr"] = "true"
	s.p.Portraits = true
	_, err = mods.AddForgeConsole(s.root)
	testOK(t, err)
	testOK(t, mods.SetEnabled(s.root, mods.ForgeID, false))
	before := maps.Clone(s.settings)
	added, err := s.addStock(ctx, plan)
	testOK(t, err)
	if len(added) != 1 || added[0].ID != mods.HawkID || !maps.Equal(s.settings, before) {
		t.Fatal(added, s.settings)
	}
	plan, err = s.planStock(ctx)
	testOK(t, err)
	if len(plan.ids) != 10 || slices.Contains(plan.ids, mods.ForgeID) || !slices.Contains(plan.ids, mods.TraskHairID) {
		t.Fatal(plan)
	}
	s.p.K1R = true
	added, err = s.addStock(ctx, plan)
	testOK(t, err)
	if len(added) != 0 {
		t.Fatal(added)
	}
	s.p.K1R = false
	replacement := importTextureReplacement(t, s.root, "pmhb05d2.tga")
	added, err = s.addStock(ctx, plan)
	testOK(t, err)
	if len(added) != 9 {
		t.Fatal(added)
	}
	layers, err := s.addonLayers()
	testOK(t, err)
	if strings.Contains(layers, mods.PMHB05ID) || strings.Contains(layers, mods.ForgeID) ||
		!strings.Contains(layers, mods.PFHC01ID) || !strings.Contains(layers, mods.PFHA01ID) || !strings.Contains(layers, mods.TraskHairID) {
		t.Fatal(layers)
	}
	testOK(t, mods.SetEnabled(s.root, replacement.ID, false))
	plan, err = s.planStock(ctx)
	testOK(t, err)
	if !slices.Equal(plan.ids, []string{mods.PMHB05ID}) {
		t.Fatal(plan)
	}
	added, err = s.addStock(ctx, plan)
	testOK(t, err)
	if len(added) != 1 || added[0].ID != mods.PMHB05ID {
		t.Fatal(added)
	}
	plan, err = s.planStock(ctx)
	testOK(t, err)
	if len(plan.ids) != 0 || !strings.Contains(plan.message(), "уже есть") {
		t.Fatal(plan)
	}
	// With only Trask missing, the hint must still identify the portrait switch.
	testOK(t, mods.Remove(s.root, mods.TraskHairID))
	s.p.Portraits = false
	plan, err = s.planStock(ctx)
	testOK(t, err)
	if len(plan.ids) != 0 || !strings.Contains(plan.hint, "Кожа, глаза и волосы") {
		t.Fatal(plan)
	}
	s.p.Portraits = true
	plan, err = s.planStock(ctx)
	testOK(t, err)
	if !slices.Equal(plan.ids, []string{mods.TraskHairID}) || !strings.Contains(plan.message(), "Волосы Траска") {
		t.Fatal(plan)
	}
	s.p.Characters, s.p.LocalModels = true, true
	s.p.ModelFiles = map[string]string{"models/N_TraskH.glb": "new head"}
	added, err = s.addStock(ctx, plan)
	testOK(t, err)
	if len(added) != 0 {
		t.Fatal("applied a stale preview after the head changed", added)
	}
}
