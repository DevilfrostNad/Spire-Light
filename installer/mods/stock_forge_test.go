package mods

import (
	"strings"
	"testing"
)

func TestReplacesForgePanel(t *testing.T) {
	for _, name := range []string{"M45AB_07E.MDL", "m45ab_07e.mdx", "M45ab_07e.glb", "m45ab_07e.kjkmdl.toml",
		"LSF_scre01.tga", "lsf_scre01.TPC", "LSF_SCRE01.TXI", "lsf_scre01.png", "lsf_scre01_N.tpc",
		"lsf_scre01_rm.png", "lsf_scre01_e.tga", "lsf_scre01_h.txi", "lsf_scre01bump.tga"} {
		if !ReplacesForgePanel(name) {
			t.Errorf("missing Forge conflict %s", name)
		}
	}
	for _, name := range []string{"m45ab_07d.mdl", "m45ab_07ee.mdx", "m45ab_07e.tga", "m12aa_01p.mdl",
		"leh_scre01_e.tga", "lsf_scre02.png", "lsf_scre01.mdl", "lsf_scre010.tpc", "lsf_scre01_backup.tga",
		"lsf_scre01.tga.bak", "Override/M45ab_07e.mdl", "lsf_scre01\\other.txi"} {
		if ReplacesForgePanel(name) {
			t.Errorf("unexpected Forge conflict %s", name)
		}
	}
}

func TestStockForgeAndHawk(t *testing.T) {
	root := t.TempDir()
	addHeadFixture(t, root, "other-screen", "lsf_scre02.tga")
	addHeadFixture(t, root, "room", "M45ab_07E.MDX")
	if available, err := StockForgeAvailable(root, true); err != nil || available {
		t.Fatal("expected room conflict before installation", available, err)
	}
	addHeadFixture(t, root, HawkID, "leh_scre01_e.tga")
	addHeadFixture(t, root, ForgeID, "lsf_scre01_e.tga")
	both := StockOptions{Forge: true, Hawk: true}
	forge, hawk := StockOptions{Forge: true}, StockOptions{Hawk: true}
	assert := func(want StockOptions) string {
		t.Helper()
		got, err := StockAvailable(root, true, both)
		check(t, err)
		layers, err := Layers(root)
		check(t, err)
		if got != want || strings.Contains(layers, ForgeID) != want.Forge ||
			strings.Contains(layers, HawkID) != want.Hawk || !strings.Contains(layers, "../Addons/other-screen") {
			t.Fatalf("want %+v, got %+v and %s", want, got, layers)
		}
		return layers
	}
	assert(hawk)
	check(t, SetEnabled(root, "room", false))
	original := assert(both)
	for _, allowed := range []StockOptions{hawk, forge, {}} {
		layers, err := LayersWithStock(root, true, allowed)
		check(t, err)
		if strings.Contains(layers, ForgeID) != allowed.Forge || strings.Contains(layers, HawkID) != allowed.Hawk {
			t.Fatal(allowed, layers)
		}
	}
	addHeadFixture(t, root, "cockpit", "LEH_Panel01.tga")
	assert(forge)
	addHeadFixture(t, root, "screen", "LSF_Scre01.TXI")
	assert(StockOptions{})
	check(t, SetEnabled(root, "cockpit", false))
	assert(hawk)
	check(t, SetEnabled(root, "screen", false))
	if got := assert(both); got != original {
		t.Fatal("original layer order changed", got)
	}
}

func TestStockForgeSources(t *testing.T) {
	root := t.TempDir()
	for id, resource := range map[string]string{
		"screen": "Textures/LSF_scre01_E.PNG", "room": "models/M45ab_07e.glb", "shape": "models/m45ab_07e.kjkmdl.toml",
	} {
		_, err := Import(root, archive(t, map[string]string{
			"mod.toml": manifest(id), resource: "fixture", "Textures/pfhc01d1.png": "fixture",
		}))
		check(t, err)
		got, err := StockAvailable(root, true, StockOptions{Forge: true, Hawk: true, PFHC01: true})
		check(t, err)
		if got != (StockOptions{Hawk: true}) {
			t.Fatal(resource, got)
		}
		check(t, SetEnabled(root, id, false))
		if ok, err := StockForgeAvailable(root, true); err != nil || !ok {
			t.Fatal(resource, err)
		}
	}
}
