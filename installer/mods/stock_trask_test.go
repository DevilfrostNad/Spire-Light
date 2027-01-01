package mods

import (
	"context"
	"strings"
	"testing"
)

func TestReplacesTraskHead(t *testing.T) {
	for _, name := range []string{"N_TraskH.MDL", "n_traskh.mdx", "n_TRASKH.glb", "n_traskh.KJKMDL.toml",
		"N_TraskH.tga", "n_traskh.TPC", "n_traskh.txi", "N_TraskH.png", "n_traskh_SLP.tga",
		"N_TRASKH_slp.PNG", "n_traskh_n.tpc", "n_traskh_rm.txi", "n_traskhbump.tga"} {
		if !ReplacesTraskHead(name) || ReplacesCarthHead(name) || ReplacesRepublicUniform(name) {
			t.Errorf("incorrect Trask head conflict for %s", name)
		}
	}
	for _, name := range []string{"p_carthh01_slp.tga", "n_repsold.mdx", "n_repsold01.tpc", "po_trask.tga",
		"n_traskh01.tga", "n_traskh01.mdl", "n_traskhd1.png", "n_traskh.toml", "n_traskh_backup.tga",
		"n_traskh_slp.tga.bak", "Override/n_traskh.mdl", "n_traskh\\other.txi"} {
		if ReplacesTraskHead(name) {
			t.Errorf("unrelated resource blocked Trask's hair: %s", name)
		}
	}
}

func TestStockTraskHeadIsolation(t *testing.T) {
	root := t.TempDir()
	addHeadFixture(t, root, CarthHairID, "p_carthh01_slp.tga")
	addHeadFixture(t, root, RepublicTrimID, "n_repsold01_rm.tga")
	addHeadFixture(t, root, "new-head", "N_TraskH.MDX")
	addHeadFixture(t, root, "new-skin", "n_traskh.TPC")
	all := StockOptions{Head: true, Trask: true, Uniform: true}
	others := StockOptions{Head: true, Uniform: true}
	assert := func(want StockOptions) string {
		t.Helper()
		got, err := StockAvailable(root, true, all)
		check(t, err)
		layers, err := Layers(root)
		check(t, err)
		if got != want || strings.Contains(layers, TraskHairID) != want.Trask ||
			strings.Contains(layers, CarthHairID) != want.Head || strings.Contains(layers, RepublicTrimID) != want.Uniform {
			t.Fatalf("want %+v, got %+v and %s", want, got, layers)
		}
		return layers
	}
	assert(others)
	check(t, SetEnabled(root, "new-head", false))
	added, err := AddStockSet(context.Background(), root, true, all)
	check(t, err)
	if len(added) != 0 {
		t.Fatal("installed Trask's hair over a replacement texture", added)
	}
	check(t, SetEnabled(root, "new-skin", false))
	added, err = AddStockSet(context.Background(), root, true, all)
	check(t, err)
	if len(added) != 1 || added[0].ID != TraskHairID {
		t.Fatal(added)
	}
	original := assert(all)
	selected, err := LayersWithStock(root, true, others)
	check(t, err)
	if strings.Contains(selected, TraskHairID) || !strings.Contains(selected, CarthHairID) || !strings.Contains(selected, RepublicTrimID) {
		t.Fatal("independent selection lost", selected)
	}
	for _, id := range []string{"new-head", "new-skin"} {
		check(t, SetEnabled(root, id, true))
		if !strings.Contains(assert(others), "../Addons/"+id+"\"") {
			t.Fatal("replacement missing", id)
		}
		check(t, SetEnabled(root, id, false))
		if got := assert(all); got != original {
			t.Fatal("layer order changed", got)
		}
	}
}
