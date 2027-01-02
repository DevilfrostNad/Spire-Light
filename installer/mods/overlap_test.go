package mods

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOverlapResourcesAndOrder(t *testing.T) {
	root := t.TempDir()
	base := []Pack{{"characters", "User/Characters"}}
	for _, name := range []string{"Drd.tga", "drd.txi", "drd.mdl", "drd.mdx"} {
		write(t, filepath.Join(root, base[0].Path, "Override", name), pixel)
	}
	report := func(n int) string {
		s, err := OverlapReport(context.Background(), root, true, base)
		check(t, err)
		if !strings.Contains(s, fmt.Sprintf("Override — %d.", n)) {
			t.Fatal(s)
		}
		return s
	}
	report(0)
	for _, id := range []string{"pack-a", "pack-b"} {
		src := folder(t, id)
		write(t, filepath.Join(src, "Override", "DRD.TPC"), nexusTestTPC())
		write(t, filepath.Join(src, "Override", "DrD.MDX"), []byte("fixture"))
		_, err := Import(root, src)
		check(t, err)
	}
	before, err := Layers(root)
	check(t, err)
	index := filepath.Join(root, "User", "Addons", indexName)
	unchangedIndex, err := os.ReadFile(index)
	check(t, err)
	// The two imported packs also share demo.tga.
	first := report(3)
	if !strings.Contains(first, "characters / Drd.tga  →  pack-a / DRD.TPC") || !strings.Contains(first, "pack-a / demo.tga  →  pack-b / demo.tga") {
		t.Fatal(first)
	}
	unchanged(t, index, unchangedIndex)
	after, err := Layers(root)
	check(t, err)
	if before != after || report(3) != first {
		t.Fatal("order changed")
	}
	check(t, Move(root, "pack-b", -1))
	if !strings.Contains(report(3), "pack-b / demo.tga  →  pack-a / demo.tga") {
		t.Fatal("stale order")
	}
	check(t, SetEnabled(root, "pack-b", false))
	if strings.Contains(report(2), "pack-b") {
		t.Fatal("disabled entry")
	}
	check(t, SetEnabled(root, "pack-a", false))
	report(0)
}

func TestOverlapCompiledAssets(t *testing.T) {
	root := t.TempDir()
	packs := []Pack{{"base", "User/Characters"}}
	for _, name := range []string{"actor.mdl", "actor.mdx", "skin.TGA", "skin.txi", "other.tpc"} {
		write(t, filepath.Join(root, packs[0].Path, "Override", name), pixel)
	}
	_, err := Import(root, archive(t, map[string]string{
		"mod.toml": manifest("source-art"), "models/Actor.glb": "mesh",
		"models/actor.kjkmdl.toml": "shape", "Textures/Skin.PNG": "skin",
		"Textures/other.txi": "ignored",
	}))
	check(t, err)
	report, err := OverlapReport(context.Background(), root, true, packs)
	check(t, err)
	for _, want := range []string{"Override — 2.", "base / actor.mdl  →  source-art / models/Actor.glb",
		"base / skin.TGA  →  source-art / Textures/Skin.PNG"} {
		if !strings.Contains(report, want) {
			t.Fatal("expected", want, report)
		}
	}
	check(t, SetEnabled(root, "source-art", false))
	report, err = OverlapReport(context.Background(), root, true, packs)
	check(t, err)
	if !strings.Contains(report, "Override — 0.") || strings.Contains(report, "source-art") {
		t.Fatal(report)
	}
}

func TestOverlapLimitsAndPreset(t *testing.T) {
	root := t.TempDir()
	src := folder(t, "sl-panels")
	base := []Pack{{"demo", "App/Demo"}}
	for i := range 10 {
		name := fmt.Sprintf("x%d.tga", i)
		write(t, filepath.Join(root, "App/Demo/Override", name), pixel)
		write(t, filepath.Join(src, "Override", name), pixel)
	}
	check(t, InstallCatalog(root, src, "sl-panels", "1.0.0", false))
	for _, full := range []bool{false, true} {
		report, err := OverlapReport(context.Background(), root, full, base)
		check(t, err)
		profile, err := LayersFor(root, full)
		check(t, err)
		if strings.Contains(profile, "sl-panels") != full || strings.Contains(report, "Ещё 4.") != full || strings.Contains(report, "x6.tga") {
			t.Fatal(report)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if s, err := OverlapReport(ctx, root, true, nil); !errors.Is(err, context.Canceled) || s != "" {
		t.Fatal(s, err)
	}
	for _, path := range []string{"../outside", "missing"} {
		s, err := OverlapReport(context.Background(), root, true, []Pack{{"bad", path}})
		if err == nil || s != "" {
			t.Fatal(s, err)
		}
	}
}

func TestOverlapUsesRuntimeMaterialCounts(t *testing.T) {
	root := t.TempDir()
	ctx := context.Background()
	builtins := []Pack{{"ship", "App/Ship"}, {"haze", "App/Haze"}}
	for _, p := range builtins {
		write(t, filepath.Join(root, p.Path, "Override", p.ID+".tga"), pixel)
	}
	// Twelve one-pixel stand-ins and four external add-ons. Several
	// replacements affect the same material, including a paused one.
	for _, id := range StockSet(allStockOptions()) {
		addHeadFixture(t, root, id, id+".tga")
	}
	_, err := Import(root, archive(t, map[string]string{
		"mod.toml": manifest("models"), "models/P_CarthH.glb": "mesh",
		"textures/PFHC01d2.png": "skin", "Override/n_traskh.mdx": "head",
		"Override/w_blstrrfl_001.mdl": "rifle", "Override/w_blstrrfl_001.mdx": "rifle",
	}))
	check(t, err)
	addHeadFixture(t, root, "hair", "p_carthh01.tga")
	addHeadFixture(t, root, "sky", "sky.tga")
	addHeadFixture(t, root, "door", "door.tga")
	allowed := allStockOptions()
	allowed.Trask, allowed.Uniform, allowed.Suit = false, false, false
	assert := func(active, paused int) {
		t.Helper()
		index := filepath.Join(root, "User", "Addons", indexName)
		before, err := os.ReadFile(index)
		check(t, err)
		report, stock, err := OverlapReportWithStock(ctx, root, true, builtins, allowed)
		check(t, err)
		wantStock, err := StockAvailable(root, true, allowed)
		check(t, err)
		layers, err := LayersWithStock(root, true, allowed)
		check(t, err)
		want := fmt.Sprintf("дополнений — %d. На паузе — %d.", active, paused)
		if !strings.Contains(report, want) || stock != wantStock || len(builtins)+strings.Count(layers, "[[layers]]") != active {
			t.Fatalf("want %s, stock %+v, got %+v and %s", want, wantStock, stock, report)
		}
		unchanged(t, index, before)
	}
	assert(12, 6)
	check(t, SetEnabled(root, "hair", false))
	assert(11, 6)
	check(t, SetEnabled(root, "models", false))
	assert(13, 3)
	allowed = allStockOptions()
	assert(16, 0)
}

func TestOverlapPausesPresetAndUnpairedNormals(t *testing.T) {
	root := t.TempDir()
	check(t, InstallCatalog(root, folder(t, "sl-panels"), "sl-panels", "1.0.0", false))
	addHeadFixture(t, root, quanonNormalsID, "leh_floor05_n.tpc")
	for _, full := range []bool{false, true} {
		report, err := OverlapReport(context.Background(), root, full, nil)
		check(t, err)
		layers, err := LayersFor(root, full)
		check(t, err)
		active := strings.Count(layers, "[[layers]]")
		if !strings.Contains(report, fmt.Sprintf("дополнений — %d. На паузе — %d.", active, 2-active)) ||
			!strings.Contains(report, "Рельеф Quanon приостановлен") || strings.Contains(layers, quanonNormalsID) {
			t.Fatal(full, report, layers)
		}
	}
}
