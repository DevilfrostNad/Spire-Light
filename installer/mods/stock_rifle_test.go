package mods

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func TestReplacesBlasterRifle(t *testing.T) {
	for _, name := range []string{"W_BlstrRfl_001.MDL", "w_blstrrfl_001.mdx", "W_BLSTRRFL_001.tga",
		"w_blstrrfl_001.TPC", "w_blstrrfl_001.txi", "W_BlstrRfl_001_RM.TGA", "w_blstrrfl_001_n.tpc",
		"w_blstrrfl_001_h.tga", "w_blstrrfl_001_e.txi", "w_blstrrfl_001bump.tga"} {
		if !ReplacesBlasterRifle(name) {
			t.Errorf("missing rifle conflict %s", name)
		}
	}
	for _, name := range []string{"w_blstrrfl_002.mdl", "w_blstrrfl_005_rm.tga", "w_blstrpstl_001.tpc",
		"iw_blstrrfl_001.tga", "w_blstrrfl_00101.tga", "w_blstrrfl_001_rm.mdx", "w_blstrrfl_001.tga.bak",
		"Override/w_blstrrfl_001.mdx", "w_blstrrfl_001\\other.txi"} {
		if ReplacesBlasterRifle(name) {
			t.Errorf("unexpected rifle conflict %s", name)
		}
	}
}

func TestStockRifleLayers(t *testing.T) {
	root := t.TempDir()
	addHeadFixture(t, root, "other-rifle", "W_BlstrRfl_002.tga")
	addHeadFixture(t, root, BlasterRifleID, "w_blstrrfl_001_rm.tga")
	addHeadFixture(t, root, BastilaSuitID, "p_bastilabb01_rm.tga")
	both := StockOptions{Suit: true, Rifle: true}
	suit, rifle := StockOptions{Suit: true}, StockOptions{Rifle: true}
	assert := func(want StockOptions) string {
		t.Helper()
		got, err := StockAvailable(root, true, both)
		check(t, err)
		layers, err := Layers(root)
		check(t, err)
		if got != want || strings.Contains(layers, BlasterRifleID) != want.Rifle ||
			strings.Contains(layers, BastilaSuitID) != want.Suit || !strings.Contains(layers, "../Addons/other-rifle") {
			t.Fatalf("want %+v, got %+v, layers %s", want, got, layers)
		}
		return layers
	}
	original := assert(both)
	layers, err := LayersWithStock(root, true, suit)
	check(t, err)
	if strings.Contains(layers, BlasterRifleID) || !strings.Contains(layers, BastilaSuitID) {
		t.Fatal(layers)
	}
	addHeadFixture(t, root, "rifle-map", "W_BlstrRfl_001_RM.TPC")
	assert(suit)
	report, err := OverlapReport(context.Background(), root, true, nil)
	check(t, err)
	if !strings.Contains(report, BlasterRifleID) || !strings.Contains(report, "rifle-map") {
		t.Fatal(report)
	}
	addHeadFixture(t, root, "rifle-model", "w_blstrrfl_001.mdl")
	check(t, SetEnabled(root, "rifle-map", false))
	assert(suit)
	addHeadFixture(t, root, "outfit", "p_bastilabb01.tga")
	assert(StockOptions{})
	check(t, SetEnabled(root, "rifle-model", false))
	assert(rifle)
	check(t, SetEnabled(root, "outfit", false))
	if got := assert(both); got != original {
		t.Fatal("original layer order changed", got)
	}
}

func TestStockRifleActivePreset(t *testing.T) {
	root := t.TempDir()
	dir := folder(t, "sl-panels")
	write(t, filepath.Join(dir, "Override", "W_BlstrRfl_001.txi"), []byte("mipmap 1"))
	check(t, InstallCatalog(root, dir, "sl-panels", "1.0.0", false))
	addHeadFixture(t, root, BlasterRifleID, "w_blstrrfl_001_rm.tga")
	for _, full := range []bool{false, true} {
		got, err := StockAvailable(root, full, StockOptions{Rifle: true})
		check(t, err)
		layers, err := LayersFor(root, full)
		check(t, err)
		if got.Rifle == full || strings.Contains(layers, BlasterRifleID) != got.Rifle || strings.Contains(layers, "sl-panels") != full {
			t.Fatal(full, got, layers)
		}
	}
}
