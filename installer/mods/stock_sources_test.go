package mods

import (
	"fmt"
	"strings"
	"testing"
)

func TestStockModelAndTextureSources(t *testing.T) {
	root := t.TempDir()
	all := StockOptions{Head: true, Trask: true, Uniform: true, Armor: true, WarDroid: true, Hawk: true, Suit: true, Rifle: true}
	effects := []struct {
		id, model, texture, suffix string
		only                       StockOptions
	}{
		{CarthHairID, "P_CarthH", "P_CarthH01", "_slp", StockOptions{Head: true}},
		{TraskHairID, "N_TraskH", "N_TraskH", "_slp", StockOptions{Trask: true}},
		{RepublicTrimID, "N_RepSold", "N_RepSold01", "_rm", StockOptions{Uniform: true}},
		{SithPlateID, "N_SithSoldier", "N_SithSoldier03", "_rm", StockOptions{Armor: true}},
		{WarDroidID, "C_DrdWar", "C_DrdWar04", "_rm", StockOptions{WarDroid: true}},
		{HawkID, "M12aa_01p", "LEH_scre01", "_e", StockOptions{Hawk: true}},
		{BastilaSuitID, "P_BastilaBB", "P_BastilaBB01", "_rm", StockOptions{Suit: true}},
		{BlasterRifleID, "W_BlstrRfl_001", "W_BlstrRfl_001", "_rm", StockOptions{Rifle: true}},
	}
	for _, e := range effects {
		addHeadFixture(t, root, e.id, e.texture+e.suffix+".tga")
	}
	// Same-stem TOML outside models/ and a TXI without a PNG in textures/
	// are not model or texture replacements. Ordinary models/*.toml
	// cannot be imported, so use the launcher's accepted TOML directories.
	unrelated := map[string]string{
		"mod.toml":             manifest("neighbors"),
		"models/P_CarthBB.glb": "other", "models/N_RepSold_F.kjkmdl.toml": "other",
		"models/N_TraskH01.glb": "other", "textures/PO_Trask.png": "portrait",
		"models/M12aa_01q.glb": "sky", "textures/LEH_scre04.png": "other",
		"textures/P_CarthH02.png": "other", "textures/N_RepSold02.png": "other",
		"textures/N_SithSoldier02.png": "other", "textures/C_DrdWar02.png": "other",
		"textures/P_BastilaBB02.png": "other", "textures/W_BlstrRfl_002.png": "other",
	}
	for _, e := range effects {
		unrelated["looks/"+e.model+".toml"] = "# fixture"
		unrelated["ui/"+e.model+".kjkmdl.toml"] = "# fixture"
		unrelated["textures/"+e.texture+".txi"] = "mipmap 1"
	}
	_, err := Import(root, archive(t, unrelated))
	check(t, err)
	layers := func(t *testing.T, blocked string) string {
		t.Helper()
		got, err := LayersWithStock(root, true, all)
		check(t, err)
		for _, e := range effects {
			if strings.Contains(got, "../Addons/"+e.id+"\"") != (e.id != blocked) {
				t.Fatalf("expected only %q suppressed, unexpected state of %s in %s", blocked, e.id, got)
			}
		}
		if !strings.Contains(got, "../Addons/neighbors\"") {
			t.Fatal("unrelated layer lost", got)
		}
		return got
	}
	original := layers(t, "")
	for i, e := range effects {
		for j, source := range []string{
			"MoDeLs/" + e.model + ".GLB",
			"models/" + e.model + ".KJKMDL.toml",
			"textures/" + e.texture + ".PNG",
			"TeXTures/" + e.texture + e.suffix + ".png",
		} {
			t.Run(e.id+"/"+source, func(t *testing.T) {
				id := fmt.Sprintf("source-%d-%d", i, j)
				_, err := Import(root, archive(t, map[string]string{"mod.toml": manifest(id), source: "fixture"}))
				check(t, err)
				available, err := StockAvailable(root, true, e.only)
				check(t, err)
				if available != (StockOptions{}) {
					t.Fatal("conflict missing from availability check", available)
				}
				if got := layers(t, e.id); !strings.Contains(got, "../Addons/"+id+"\"") {
					t.Fatal("replacement missing", got)
				}
				check(t, SetEnabled(root, id, false))
				available, err = StockAvailable(root, true, all)
				check(t, err)
				if available != all || layers(t, "") != original {
					t.Fatal("disabling the replacement did not restore the original profile", available)
				}
			})
		}
	}
}
