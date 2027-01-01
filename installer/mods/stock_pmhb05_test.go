package mods

import (
	"strings"
	"testing"
)

func TestReplacesPMHB05(t *testing.T) {
	for _, stage := range []string{"", "d1", "D2", "d3", "D"} {
		for _, suffix := range []string{".TGA", ".tpc", ".txi", ".png", "_SLP.tga", "_n.PNG", "_rm.tpc", "_e.txi", "bump.tga"} {
			name := "PmHb05" + stage + suffix
			if !ReplacesPMHB05(name) || ReplacesPFHC01(name) {
				t.Errorf("incorrect player head conflict for %s", name)
			}
		}
	}
	for _, name := range []string{"PMHB05.MDL", "pmhb05.mdx", "PmHb05.glb", "pmhb05.KJKMDL.TOML"} {
		if !ReplacesPMHB05(name) {
			t.Errorf("missing model conflict for %s", name)
		}
	}
	for _, name := range []string{"PFHC01D1.tga", "PMHB04.glb", "PMHA05.tpc", "pfhb05.mdl", "po_pmhb5.tga",
		"po_pmhb5d3.png", "pmhb05d4.tga", "pmhb05d1.mdl", "pmhb05d.glb", "pmhb05.toml", "pmhb05_backup.png",
		"pmhb05_n.tga.bak", "Override/PMHB05.tga", "pmhb05\\other.txi"} {
		if ReplacesPMHB05(name) {
			t.Errorf("unrelated resource blocked PMHB05: %s", name)
		}
	}
}

func TestStockPMHB05HeadIsolation(t *testing.T) {
	root := t.TempDir()
	_, err := AddPMHB05(root)
	check(t, err)
	_, err = AddPFHC01(root)
	check(t, err)
	_, err = Import(root, archive(t, map[string]string{
		"mod.toml": manifest("neighbors"), "models/PMHB04.glb": "other head",
		"textures/po_pmhb5d3.png": "portrait", "textures/pmhb05.txi": "mipmap 1",
		"textures/PMHC05_slp.png": "other mask", "looks/pmhb05.toml": "# ordinary TOML",
	}))
	check(t, err)
	both := StockOptions{PMHB05: true, PFHC01: true}
	male, female := StockOptions{PMHB05: true}, StockOptions{PFHC01: true}
	assert := func(want StockOptions) string {
		t.Helper()
		got, err := StockAvailable(root, true, both)
		check(t, err)
		layers, err := Layers(root)
		check(t, err)
		if got != want || strings.Contains(layers, PMHB05ID) != want.PMHB05 ||
			strings.Contains(layers, PFHC01ID) != want.PFHC01 || !strings.Contains(layers, "../Addons/neighbors") {
			t.Fatalf("want %+v, got %+v and %s", want, got, layers)
		}
		return layers
	}
	original := assert(both)
	for _, allowed := range []StockOptions{male, female, {}} {
		layers, err := LayersWithStock(root, true, allowed)
		check(t, err)
		if strings.Contains(layers, PMHB05ID) != allowed.PMHB05 || strings.Contains(layers, PFHC01ID) != allowed.PFHC01 {
			t.Fatal(allowed, layers)
		}
	}
	for id, resource := range map[string]string{
		"mesh": "MoDeLs/PMHB05.GLB", "shape": "models/pmhb05.kjkmdl.toml",
		"diffuse": "textures/pmhb05D2.PNG", "map": "Textures/PMHB05d3_n.png",
	} {
		_, err := Import(root, archive(t, map[string]string{"mod.toml": manifest(id), resource: "fixture"}))
		check(t, err)
		assert(female)
		check(t, SetEnabled(root, id, false))
		assert(both)
	}
	addHeadFixture(t, root, "male-head", "PMHB05D1.tpc")
	addHeadFixture(t, root, "female-head", "pfhc01.mdx")
	assert(StockOptions{})
	check(t, SetEnabled(root, "male-head", false))
	assert(male)
	check(t, SetEnabled(root, "female-head", false))
	if got := assert(both); got != original {
		t.Fatal("original layer order changed", got)
	}
}
