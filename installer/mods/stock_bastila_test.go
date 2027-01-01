package mods

import (
	"strings"
	"testing"
)

func TestReplacesBastilaSuit(t *testing.T) {
	for _, name := range []string{"P_BastilaBB.MDL", "p_bastilabb.mdx", "P_BastilaBB01.tga", "p_bastilabb01.TXI",
		"p_bastilabb01.tpc", "P_BASTILABB01_RM.TGA", "p_bastilabb01_n.tpc", "p_bastilabb01bump.txi",
		"p_bastilabb01_e.tga", "p_bastilabb01_h.tpc", "p_bastilabb01_slp.txi"} {
		if !ReplacesBastilaSuit(name) {
			t.Errorf("missing suit conflict %s", name)
		}
	}
	for _, name := range []string{"p_bastilah.mdl", "p_bastilah01.tpc", "p_bastilaba.mdx", "p_bastilabb02_rm.tga",
		"p_bastilab01.tga", "p_bastillabb01.tga", "p_bastilabb01.mdl", "p_bastilabb01_backup.tga",
		"p_bastilabb01.tga.bak", "Override/P_BastilaBB.mdl", "p_bastilabb01\\test.txi"} {
		if ReplacesBastilaSuit(name) {
			t.Errorf("unexpected suit conflict %s", name)
		}
	}
}

func TestStockBastilaSuit(t *testing.T) {
	root := t.TempDir()
	addHeadFixture(t, root, "bastila-head", "P_BastilaH01.tga")
	addHeadFixture(t, root, "alternate", "p_bastilabb02.tpc")
	addHeadFixture(t, root, CarthHairID, "p_carthh01.tga")
	addHeadFixture(t, root, BastilaSuitID, "p_bastilabb01_rm.tga")
	both := StockOptions{Head: true, Suit: true}
	head, suit := StockOptions{Head: true}, StockOptions{Suit: true}
	assert := func(want StockOptions) string {
		t.Helper()
		got, err := StockAvailable(root, true, both)
		check(t, err)
		layers, err := Layers(root)
		check(t, err)
		if got != want || strings.Contains(layers, BastilaSuitID) != want.Suit ||
			strings.Contains(layers, CarthHairID) != want.Head || !strings.Contains(layers, "../Addons/bastila-head") ||
			!strings.Contains(layers, "../Addons/alternate") {
			t.Fatalf("want %+v, got %+v, layers %s", want, got, layers)
		}
		return layers
	}
	original := assert(both)
	layers, err := LayersWithStock(root, true, head)
	check(t, err)
	if strings.Contains(layers, BastilaSuitID) || !strings.Contains(layers, CarthHairID) {
		t.Fatal(layers)
	}
	addHeadFixture(t, root, "suit-model", "P_BastilaBB.mdx")
	assert(head)
	addHeadFixture(t, root, "suit-texture", "P_BastilaBB01.TPC")
	check(t, SetEnabled(root, "suit-model", false))
	assert(head)
	addHeadFixture(t, root, "carth", "p_carthh.mdl")
	assert(StockOptions{})
	check(t, SetEnabled(root, "suit-texture", false))
	assert(suit)
	check(t, SetEnabled(root, "carth", false))
	if got := assert(both); got != original {
		t.Fatal("original layer order changed", got)
	}
}
