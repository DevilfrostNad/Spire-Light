package mods

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReplacesWarDroid(t *testing.T) {
	for _, name := range []string{"C_DrdWar.MDL", "c_drdwar.mdx", "c_drdwar04.tga", "C_DRDWAR04.TPC",
		"c_drdwar04.txi", "C_DrdWar04_RM.TGA", "c_drdwar04_n.tpc", "c_drdwar04_e.txi",
		"c_drdwar04_h.tga", "c_drdwar04bump.txi"} {
		if !ReplacesWarDroid(name) {
			t.Errorf("missed %s", name)
		}
	}
	for _, name := range []string{"c_drdwar01.tga", "c_drdwar03_rm.tpc", "c_drdwar02.tga", "C_DrdWar02_RM.TPC", "c_drdwar.txi", "c_drdwar04.mdl",
		"c_drdwar040.tpc", "c_drdwar04_backup.tga", "c_drdwar04.tga.bak", "n_sithsoldier03_rm.tga",
		"Override/c_drdwar.mdl", "c_drdwar04\\other.tpc", "c_drdwar04:other.txi"} {
		if ReplacesWarDroid(name) {
			t.Errorf("unexpected droid match %s", name)
		}
	}
}

func TestStockWarDroidIndependent(t *testing.T) {
	root := t.TempDir()
	addHeadFixture(t, root, "other-droid", "C_DrdWar02_RM.tga")
	addHeadFixture(t, root, CarthHairID, "p_carthh01.tga")
	addHeadFixture(t, root, RepublicTrimID, "n_repsold01.tga")
	addHeadFixture(t, root, SithPlateID, "n_sithsoldier03_rm.tga")
	addHeadFixture(t, root, WarDroidID, "c_drdwar04_rm.tga")
	if available, err := StockWarDroidAvailable(root, true); err != nil || !available {
		t.Fatal("droid blocked by itself or another texture variant", err)
	}
	index := filepath.Join(root, "User", "Addons", indexName)
	assertLayers := func(allow, want StockOptions) string {
		t.Helper()
		before, err := os.ReadFile(index)
		check(t, err)
		profile, err := LayersWithStock(root, true, allow)
		check(t, err)
		for id, present := range map[string]bool{
			CarthHairID: want.Head, RepublicTrimID: want.Uniform, SithPlateID: want.Armor,
			WarDroidID: want.WarDroid, "other-droid": true,
		} {
			if strings.Contains(profile, "../Addons/"+id+"\"") != present {
				t.Fatalf("want %s present=%v, got %s", id, present, profile)
			}
		}
		if allow.WarDroid {
			legacy, err := LayersWithStockArmor(root, true, allow.Head, allow.Uniform, allow.Armor)
			check(t, err)
			if legacy != profile {
				t.Fatal("inconsistent stock droid default")
			}
		}
		unchanged(t, index, before)
		return profile
	}
	all := StockOptions{Head: true, Uniform: true, Armor: true, WarDroid: true}
	original := assertLayers(all, all)
	for _, selection := range []StockOptions{
		{}, {WarDroid: true}, {Head: true, Armor: true}, {Uniform: true, WarDroid: true},
		{Head: true, Uniform: true, Armor: true},
	} {
		assertLayers(selection, selection)
	}

	// One unrelated pack can replace several materials in the same scan.
	_, err := Import(root, archive(t, map[string]string{
		"mod.toml":                 manifest("mixed"),
		"Override/C_DrdWar04.TPC":  string(pixel),
		"Override/N_RepSold01.tga": string(pixel),
	}))
	check(t, err)
	if got := assertLayers(all, StockOptions{Head: true, Armor: true}); !strings.Contains(got, "../Addons/mixed") {
		t.Fatal("missing replacement", got)
	}
	check(t, SetEnabled(root, "mixed", false))
	if got := assertLayers(all, all); got != original {
		t.Fatal("stored layer order was lost", got)
	}
	check(t, SetEnabled(root, WarDroidID, false))
	assertLayers(all, StockOptions{Head: true, Uniform: true, Armor: true})
}

func TestStockWarDroidActivePreset(t *testing.T) {
	root := t.TempDir()
	dir := folder(t, "sl-panels")
	write(t, filepath.Join(dir, "Override", "C_DrdWar.mdx"), []byte("fixture"))
	check(t, InstallCatalog(root, dir, "sl-panels", "1.0.0", false))
	if ok, err := StockWarDroidAvailable(root, true); err != nil || ok {
		t.Fatal("expected a conflict before droid installation", ok, err)
	}
	addHeadFixture(t, root, WarDroidID, "c_drdwar04_rm.tga")
	for _, full := range []bool{false, true} {
		available, err := StockWarDroidAvailable(root, full)
		check(t, err)
		layers, err := LayersFor(root, full)
		check(t, err)
		if available == full || strings.Contains(layers, WarDroidID) != available || strings.Contains(layers, "sl-panels") != full {
			t.Fatal(full, available, layers)
		}
	}
}
