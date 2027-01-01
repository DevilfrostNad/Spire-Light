package mods

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReplacesSithArmor(t *testing.T) {
	for _, name := range []string{"N_SithSoldier.MDL", "n_sithsoldier.mdx", "n_sithsoldier03.tga", "N_SITHSOLDIER03.TPC",
		"n_sithsoldier03.txi", "N_SithSoldier03_RM.TGA", "n_sithsoldier03_n.tpc", "n_sithsoldier03_e.txi",
		"n_sithsoldier03_h.tga", "n_sithsoldier03bump.txi"} {
		if !ReplacesSithArmor(name) {
			t.Errorf("missed %s", name)
		}
	}
	for _, name := range []string{"n_sithsoldier01.tga", "n_sithsoldier01_rm.tpc", "N_SithSoldier02.TXI", "n_sithsoldier02_n.tga",
		"n_sithsoldier04.tpc", "n_sithsoldier03.mdl", "n_sithsoldier03_backup.tga", "n_sithsoldier03.tga.bak",
		"n_repsold01.tga", "Override/n_sithsoldier.mdl", "n_sithsoldier03\\other.tpc", "n_sithsoldier03:other.txi"} {
		if ReplacesSithArmor(name) {
			t.Errorf("unexpected armor match %s", name)
		}
	}
}

func TestStockArmorIndependent(t *testing.T) {
	root := t.TempDir()
	addHeadFixture(t, root, "plate-one", "N_SithSoldier01.tga")
	addHeadFixture(t, root, "plate-two", "n_sithsoldier02_rm.tpc")
	addHeadFixture(t, root, CarthHairID, "p_carthh01.tga")
	addHeadFixture(t, root, RepublicTrimID, "n_repsold01.tga")
	addHeadFixture(t, root, SithPlateID, "n_sithsoldier03_rm.tga")
	if available, err := StockArmorAvailable(root, true); err != nil || !available {
		t.Fatal("armor blocked by itself or another texture variant", err)
	}
	index := filepath.Join(root, "User", "Addons", indexName)
	assertLayers := func(allow, want stockMaterials) string {
		t.Helper()
		before, err := os.ReadFile(index)
		check(t, err)
		profile, err := LayersWithStockArmor(root, true, allow.head, allow.uniform, allow.armor)
		check(t, err)
		for id, present := range map[string]bool{
			CarthHairID: want.head, RepublicTrimID: want.uniform, SithPlateID: want.armor,
			"plate-one": true, "plate-two": true,
		} {
			if strings.Contains(profile, "../Addons/"+id+"\"") != present {
				t.Fatalf("want %s present=%v, got %s", id, present, profile)
			}
		}
		if allow.armor {
			legacy, err := LayersWithStockMaterials(root, true, allow.head, allow.uniform)
			check(t, err)
			if legacy != profile {
				t.Fatal("inconsistent stock armor default")
			}
		}
		unchanged(t, index, before)
		return profile
	}
	all := stockMaterials{head: true, uniform: true, armor: true}
	withoutArmor := stockMaterials{head: true, uniform: true}
	onlyArmor := stockMaterials{armor: true}
	original := assertLayers(all, all)
	assertLayers(withoutArmor, withoutArmor)
	assertLayers(onlyArmor, onlyArmor)
	addHeadFixture(t, root, "plate-replacement", "N_SithSoldier03.TPC")
	if got := assertLayers(all, withoutArmor); !strings.Contains(got, "../Addons/plate-replacement") {
		t.Fatal("missing replacement", got)
	}
	check(t, SetEnabled(root, "plate-replacement", false))
	if got := assertLayers(all, all); got != original {
		t.Fatal("stored layer order was lost", got)
	}
	addHeadFixture(t, root, "face", "P_CarthH01.tpc")
	addHeadFixture(t, root, "uniform", "N_RepSold.MDX")
	assertLayers(all, onlyArmor)
	check(t, SetEnabled(root, SithPlateID, false))
	assertLayers(all, stockMaterials{})
}

func TestStockArmorActivePreset(t *testing.T) {
	root := t.TempDir()
	dir := folder(t, "sl-panels")
	write(t, filepath.Join(dir, "Override", "N_SithSoldier.mdx"), []byte("fixture"))
	check(t, InstallCatalog(root, dir, "sl-panels", "1.0.0", false))
	if ok, err := StockArmorAvailable(root, true); err != nil || ok {
		t.Fatal("expected a conflict before armor installation", ok, err)
	}
	addHeadFixture(t, root, SithPlateID, "n_sithsoldier03_rm.tga")
	for _, full := range []bool{false, true} {
		available, err := StockArmorAvailable(root, full)
		check(t, err)
		layers, err := LayersFor(root, full)
		check(t, err)
		if available == full || strings.Contains(layers, SithPlateID) != available || strings.Contains(layers, "sl-panels") != full {
			t.Fatal(full, available, layers)
		}
	}
}
