package mods

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReplacesRepublicUniform(t *testing.T) {
	for _, name := range []string{"N_RepSold.MDL", "n_repsold.mdx", "n_repsold01.tga", "N_REPSOLD01.TPC",
		"n_repsold01.txi", "n_repsold01_n.tpc", "N_RepSold01_RM.TGA", "n_repsold01_h.txi",
		"n_repsold01_e.tpc", "n_repsold01_bump.txi", "n_repsold01b.tga"} {
		if !ReplacesRepublicUniform(name) {
			t.Errorf("missed %s", name)
		}
	}
	for _, name := range []string{"n_repsold_f.mdl", "N_RepSold_F.mdx", "n_repsold_f01.tga", "n_repsold_f01_rm.tpc",
		"n_repsoldh.mdl", "n_repsold01.mdl", "n_repsold02.tpc", "n_repsold01.tga.bak", "n_repsold01_backup.tga",
		"n_traskh.mdl", "p_carthh01.tga", "Override/n_repsold.mdx", "n_repsold01\\other.tpc", "n_repsold01:other.txi"} {
		if ReplacesRepublicUniform(name) {
			t.Errorf("unexpected uniform match %s", name)
		}
	}
}

func TestStockMaterialsIndependent(t *testing.T) {
	root := t.TempDir()
	addHeadFixture(t, root, "female", "N_RepSold_F01.tga")
	addHeadFixture(t, root, CarthHairID, "p_carthh01.tga")
	addHeadFixture(t, root, RepublicTrimID, "n_repsold01.tga")
	index := filepath.Join(root, "User", "Addons", indexName)
	assertLayers := func(allowHead, allowUniform, wantHead, wantUniform bool) string {
		t.Helper()
		before, err := os.ReadFile(index)
		check(t, err)
		profile, err := LayersWithStockMaterials(root, true, allowHead, allowUniform)
		check(t, err)
		if strings.Contains(profile, CarthHairID) != wantHead || strings.Contains(profile, RepublicTrimID) != wantUniform ||
			!strings.Contains(profile, "../Addons/female") {
			t.Fatalf("want hair=%v trim=%v, got %s", wantHead, wantUniform, profile)
		}
		if allowUniform {
			legacy, err := LayersWithStockHead(root, true, allowHead)
			check(t, err)
			if legacy != profile {
				t.Fatal("inconsistent stock material defaults")
			}
		}
		unchanged(t, index, before)
		return profile
	}
	original := assertLayers(true, true, true, true)
	assertLayers(true, false, true, false)
	assertLayers(false, true, false, true)
	assertLayers(false, false, false, false)

	addHeadFixture(t, root, "uniform", "N_RepSold.MDX")
	assertLayers(true, true, true, false)
	addHeadFixture(t, root, "face", "P_CarthH01.tpc")
	if got := assertLayers(true, true, false, false); !strings.Contains(got, "../Addons/face") || !strings.Contains(got, "../Addons/uniform") {
		t.Fatal("missing replacement", got)
	}
	check(t, SetEnabled(root, "uniform", false))
	assertLayers(true, true, false, true)
	check(t, SetEnabled(root, "face", false))
	if got := assertLayers(true, true, true, true); got != original {
		t.Fatal("stored layer order was lost", got)
	}
	check(t, SetEnabled(root, RepublicTrimID, false))
	assertLayers(true, true, true, false)
}

func TestStockUniformActivePreset(t *testing.T) {
	root := t.TempDir()
	dir := folder(t, "sl-panels")
	write(t, filepath.Join(dir, "Override", "N_RepSold01_rm.tpc"), []byte("fixture"))
	check(t, InstallCatalog(root, dir, "sl-panels", "1.0.0", false))
	if ok, err := StockUniformAvailable(root, true); err != nil || ok {
		t.Fatal("expected a conflict before trim installation", ok, err)
	}
	addHeadFixture(t, root, CarthHairID, "p_carthh01.tga")
	addHeadFixture(t, root, RepublicTrimID, "n_repsold01.tga")
	for _, full := range []bool{false, true} {
		available, err := StockUniformAvailable(root, full)
		check(t, err)
		head, err := StockHeadAvailable(root, full)
		check(t, err)
		layers, err := LayersFor(root, full)
		check(t, err)
		if !head || !strings.Contains(layers, CarthHairID) || available == full ||
			strings.Contains(layers, RepublicTrimID) != available || strings.Contains(layers, "sl-panels") != full {
			t.Fatal(full, available, head, layers)
		}
	}
}
