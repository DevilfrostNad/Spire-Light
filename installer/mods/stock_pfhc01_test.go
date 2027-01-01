package mods

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReplacesPFHC01(t *testing.T) {
	for _, stage := range []string{"", "D1", "d2", "D3", "d"} {
		for _, suffix := range []string{".TGA", ".tpc", ".TxI", ".PNG", "_SLP.tga", "_n.tpc", "_rm.TXI", "_e.png", "bump.tga"} {
			if name := "PfHc01" + stage + suffix; !ReplacesPFHC01(name) {
				t.Errorf("missing head conflict %s", name)
			}
		}
		if ReplacesPFHC01("po_pfhc1" + stage + ".tga") {
			t.Errorf("portrait at stage %q blocked the head", stage)
		}
	}
	for _, name := range []string{"PFHC01.mdl", "pfhc01.MDX", "PFHC01.glb", "pfhc01.KJKMDL.TOML"} {
		if !ReplacesPFHC01(name) {
			t.Errorf("missing head model %s", name)
		}
	}
	for _, name := range []string{"pfhc02.tga", "pmhc01.mdl", "p_carthh01.tga", "pfhc01d4.tpc", "pfhc01d1.mdl",
		"pfhc01d2.glb", "pfhc01.tga.bak", "pfhc01d_something.png", "Override/PFHC01.mdx", "pfhc01\\other.txi"} {
		if ReplacesPFHC01(name) {
			t.Errorf("unexpected head conflict %s", name)
		}
	}
}

func TestPFHC01Layers(t *testing.T) {
	root := t.TempDir()
	addHeadFixture(t, root, PFHC01ID, "pfhc01_slp.tga")
	addHeadFixture(t, root, CarthHairID, "p_carthh01_slp.tga")
	_, err := Import(root, archive(t, map[string]string{
		"mod.toml": manifest("other"), "Override/PO_PFHC1d2.tga": string(pixel),
		"models/PFHC02.glb": "other", "textures/pfhc01d1.txi": "mipmap 1",
	}))
	check(t, err)
	both := StockOptions{Head: true, PFHC01: true}
	assert := func(active bool) string {
		t.Helper()
		got, err := StockAvailable(root, true, both)
		check(t, err)
		layers, err := Layers(root)
		check(t, err)
		if !got.Head || got.PFHC01 != active || strings.Contains(layers, PFHC01ID) != active ||
			!strings.Contains(layers, CarthHairID) || !strings.Contains(layers, "../Addons/other") {
			t.Fatalf("PFHC01 active=%v, got %+v and %s", active, got, layers)
		}
		return layers
	}
	original := assert(true)
	layers, err := LayersWithStock(root, true, StockOptions{Head: true})
	check(t, err)
	if strings.Contains(layers, PFHC01ID) || !strings.Contains(layers, CarthHairID) {
		t.Fatal(layers)
	}
	for id, resource := range map[string]string{
		"mesh": "MoDeLs/PFHC01.GLB", "shape": "models/pfhc01.kjkmdl.toml",
		"skin": "Textures/PFHC01d2.PNG", "map": "textures/pfhc01D3_N.png",
		"legacy": "oVeRRiDe/pfhc01D1.txi",
	} {
		_, err := Import(root, archive(t, map[string]string{"mod.toml": manifest(id), resource: "fixture"}))
		check(t, err)
		assert(false)
		check(t, SetEnabled(root, id, false))
		assert(true)
	}
	dir := folder(t, "catalog-head")
	write(t, filepath.Join(dir, "Override", "PFHC01d.TPC"), []byte("fixture"))
	check(t, InstallCatalog(root, dir, "catalog-head", "1.0.0", false))
	assert(false)
	check(t, SetEnabled(root, "catalog-head", false))
	if got := assert(true); got != original {
		t.Fatal("original layer order changed", got)
	}
	check(t, SetEnabled(root, "catalog-head", true))
	assert(false)
}

func TestPFHC01SourceLinks(t *testing.T) {
	root := t.TempDir()
	addHeadFixture(t, root, "other", "pfhc02.tga")
	if err := os.Symlink(t.TempDir(), filepath.Join(root, "User", "Addons", "other", "models")); err != nil {
		t.Skip(err)
	}
	_, err := StockAvailable(root, true, StockOptions{PFHC01: true})
	rejected(t, err)
	// A source folder can also replace a companion. Skip the scan only
	// when there are no stock materials to protect.
	_, err = StockAvailable(root, true, StockOptions{Head: true})
	rejected(t, err)
	_, err = StockAvailable(root, true, StockOptions{})
	check(t, err)
}
