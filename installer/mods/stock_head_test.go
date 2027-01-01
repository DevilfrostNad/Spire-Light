package mods

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReplacesCarthHead(t *testing.T) {
	for _, name := range []string{"P_CarthH.MDL", "p_carthh.mdx", "P_CarthH01.TGA", "p_carthh01.tpc",
		"p_carthh01.TXI", "p_carthh01_slp.tga", "P_CarthH01_RM.TPC", "p_carthh01bump.txi"} {
		if !ReplacesCarthHead(name) {
			t.Errorf("missed %s", name)
		}
	}
	for _, name := range []string{"p_carthbb.mdl", "p_carthbb01.tga", "p_carthh02.tpc", "p_carthh.tga",
		"p_carthh01.mdl", "p_carthh01.tga.bak", "n_traskh.mdx", "override/p_carthh.mdl",
		"p_carthh01/other.tga", "p_carthh01\\other.tpc", "p_carthh01:other.txi"} {
		if ReplacesCarthHead(name) {
			t.Errorf("unexpected head match %s", name)
		}
	}
}

func TestReplacesPFHA01(t *testing.T) {
	for _, stage := range []string{"", "D1", "d2", "D3", "d"} {
		for _, suffix := range []string{".TGA", ".tpc", ".TxI", ".PNG", "_SLP.tga", "_n.PNG", "_rm.tpc", "_e.txi", "bump.tga"} {
			name := "PfHa01" + stage + suffix
			if !ReplacesPFHA01(name) || ReplacesPFHC01(name) || ReplacesPMHB05(name) {
				t.Errorf("incorrect player head conflict for %s", name)
			}
		}
		if ReplacesPFHA01("po_pfha1" + stage + ".tga") {
			t.Errorf("portrait at stage %q blocked the head", stage)
		}
	}
	for _, name := range []string{"PFHA01.MDL", "pfha01.mdx", "PfHa01.glb", "pfha01.KJKMDL.TOML"} {
		if !ReplacesPFHA01(name) {
			t.Errorf("missing model conflict for %s", name)
		}
	}
	for _, name := range []string{"pfhc01d.tpc", "pmhb05_slp.tga", "pfha02.mdl", "pmha01.glb", "pfha01d4.tga",
		"pfha01d1.mdx", "pfha01d.glb", "pfha01.toml", "pfha01_backup.png", "pfha01_n.tga.bak", "Override/PFHA01.tga"} {
		if ReplacesPFHA01(name) {
			t.Errorf("unrelated resource blocked PFHA01: %s", name)
		}
	}
}

func addHeadFixture(t *testing.T, root, id, name string) {
	t.Helper()
	_, err := Import(root, archive(t, map[string]string{
		"mod.toml":         manifest(id),
		"oVeRRide/" + name: string(pixel),
	}))
	check(t, err)
}

func TestStockHeadLayers(t *testing.T) {
	root := t.TempDir()
	addHeadFixture(t, root, "clothes", "P_CarthBB01.tga")
	addHeadFixture(t, root, CarthHairID, "p_carthh01.tga")
	report := func(allow, available, hair bool) string {
		t.Helper()
		index := filepath.Join(root, "User", "Addons", indexName)
		before, err := os.ReadFile(index)
		check(t, err)
		got, err := StockHeadAvailable(root, true)
		check(t, err)
		layers, err := LayersWithStockHead(root, true, allow)
		check(t, err)
		if got != available || strings.Contains(layers, CarthHairID) != hair || !strings.Contains(layers, "../Addons/clothes") {
			t.Fatal(got, layers)
		}
		if allow {
			legacy, err := LayersFor(root, true)
			check(t, err)
			if legacy != layers {
				t.Fatal("inconsistent profile", legacy, layers)
			}
		}
		unchanged(t, index, before)
		return layers
	}
	original := report(true, true, true)
	report(false, true, false)
	addHeadFixture(t, root, "replacement", "P_CarthH01_rm.tpc")
	if !strings.Contains(report(true, false, false), "../Addons/replacement") {
		t.Fatal("replacement missing")
	}
	check(t, Move(root, "replacement", -1))
	report(true, false, false)
	check(t, SetEnabled(root, "replacement", false))
	if got := report(true, true, true); got != original {
		t.Fatal("stock layer or order was lost", got)
	}
	check(t, SetEnabled(root, CarthHairID, false))
	report(true, true, false)
}

func TestStockHeadActivePreset(t *testing.T) {
	root := t.TempDir()
	dir := folder(t, "sl-panels")
	write(t, filepath.Join(dir, "Override", "P_CarthH.mdl"), []byte("fixture"))
	check(t, InstallCatalog(root, dir, "sl-panels", "1.0.0", false))
	// The UI must see a conflict before the user adds the stock hair.
	if ok, err := StockHeadAvailable(root, true); err != nil || ok {
		t.Fatal(ok, err)
	}
	addHeadFixture(t, root, CarthHairID, "p_carthh01.tga")
	for _, full := range []bool{false, true} {
		available, err := StockHeadAvailable(root, full)
		check(t, err)
		layers, err := LayersFor(root, full)
		check(t, err)
		if available == full || strings.Contains(layers, CarthHairID) == full || strings.Contains(layers, "sl-panels") != full {
			t.Fatal(full, available, layers)
		}
	}
}

func TestStockHeadChecksLoadedLayersOnly(t *testing.T) {
	root := t.TempDir()
	addHeadFixture(t, root, CarthHairID, "p_carthh01.tga")
	dir := filepath.Join(root, "User", "Addons")
	write(t, filepath.Join(dir, CarthHairID, "oVeRRide", "p_carthh01.tga"), []byte("modified"))
	if layers, err := LayersWithStockHead(root, true, false); err != nil || layers != "" {
		t.Fatal(layers, err)
	}
	if layers, err := Layers(root); err == nil || layers != "" {
		t.Fatal("modified hair loaded", layers, err)
	}
	addHeadFixture(t, root, "replacement", "p_carthh01.tga")
	if layers, err := Layers(root); err != nil || strings.Contains(layers, CarthHairID) || !strings.Contains(layers, "replacement") {
		t.Fatal(layers, err)
	}
	write(t, filepath.Join(dir, "replacement", "oVeRRide", "p_carthh01.tga"), []byte("modified"))
	if layers, err := Layers(root); err == nil || layers != "" {
		t.Fatal("modified replacement loaded", layers, err)
	}
}

func TestStockHeadRejectsLinkedOverride(t *testing.T) {
	root := t.TempDir()
	_, err := Import(root, archive(t, map[string]string{"mod.toml": manifest("area"), "looks/a.toml": "# test"}))
	check(t, err)
	addHeadFixture(t, root, CarthHairID, "p_carthh01.tga")
	if err := os.Symlink(t.TempDir(), filepath.Join(root, "User", "Addons", "area", "Override")); err != nil {
		t.Skip(err)
	}
	if ok, err := StockHeadAvailable(root, true); err == nil || ok {
		t.Fatal(ok, err)
	}
	if layers, err := Layers(root); err == nil || layers != "" {
		t.Fatal(layers, err)
	}
}
