package mods

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestStockSetOrderAndRepeat(t *testing.T) {
	root := t.TempDir()
	all := StockOptions{
		PFHC01: true, PMHB05: true, Head: true, Uniform: true, Armor: true,
		WarDroid: true, Suit: true, Rifle: true, Hawk: true, Forge: true,
	}
	want := []string{PFHC01ID, PMHB05ID, CarthHairID, RepublicTrimID, SithPlateID,
		WarDroidID, BastilaSuitID, BlasterRifleID, HawkID, ForgeID}
	if got := StockSet(all); !slices.Equal(got, want) || len(StockSet(StockOptions{})) != 0 {
		t.Fatal(got)
	}
	first, err := AddStockSet(context.Background(), root, true, all)
	check(t, err)
	layers, err := LayersWithStock(root, true, all)
	check(t, err)
	if len(first) != len(want) {
		t.Fatal(first)
	}
	for i, id := range want {
		if first[i].ID != id || !first[i].Enabled || !strings.Contains(layers, "../Addons/"+id+"\"") {
			t.Fatal(id, first[i], layers)
		}
	}
	again, err := AddStockSet(context.Background(), root, true, all)
	check(t, err)
	rows, err := List(root)
	check(t, err)
	if len(again) != 0 || !slices.Equal(rows, first) {
		t.Fatal(again, rows)
	}
}

func TestStockSetRespectsSelectionAndOrder(t *testing.T) {
	root := t.TempDir()
	_, err := AddForgeConsole(root)
	check(t, err)
	check(t, SetEnabled(root, ForgeID, false))
	_, err = Import(root, archive(t, map[string]string{
		"mod.toml": manifest("heads"), "models/PMHB05.glb": "mesh", "textures/PFHC01d2.png": "skin",
	}))
	check(t, err)
	check(t, Move(root, ForgeID, 1))
	// This managed replacement is active only in the full preset.
	dir := folder(t, "sl-panels")
	write(t, filepath.Join(dir, "Override", "W_BlstrRfl_001.tga"), pixel)
	check(t, InstallCatalog(root, dir, "sl-panels", "1.0.0", false))
	want, err := List(root)
	check(t, err)
	allowed := StockOptions{PFHC01: true, PMHB05: true, Rifle: true, Hawk: true, Forge: true}
	if got := StockSet(allowed); !slices.Equal(got, []string{PFHC01ID, PMHB05ID, BlasterRifleID, HawkID, ForgeID}) {
		t.Fatal(got)
	}
	for _, step := range []struct {
		full bool
		id   string
	}{{true, HawkID}, {false, BlasterRifleID}} {
		added, err := AddStockSet(context.Background(), root, step.full, allowed)
		check(t, err)
		if len(added) != 1 || added[0].ID != step.id || !added[0].Enabled {
			t.Fatal(step, added)
		}
		want = append(want, added...)
		got, err := List(root)
		check(t, err)
		if !slices.Equal(got, want) {
			t.Fatal("changed existing order or enabled state", got)
		}
	}
}

func TestStockSetNoPartialInstall(t *testing.T) {
	for _, reason := range []string{"cancelled", "occupied last folder"} {
		t.Run(reason, func(t *testing.T) {
			root := t.TempDir()
			_, err := Import(root, folder(t, "existing"))
			check(t, err)
			dir := filepath.Join(root, "User", "Addons")
			index := filepath.Join(dir, indexName)
			before, err := os.ReadFile(index)
			check(t, err)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			userFile := filepath.Join(dir, ForgeID, "keep.txt")
			if reason == "cancelled" {
				cancel()
			} else {
				write(t, userFile, []byte("mine"))
			}
			added, err := AddStockSet(ctx, root, true, StockOptions{Uniform: true, Hawk: true, Forge: true})
			if err == nil || len(added) != 0 || ctx.Err() != nil && !errors.Is(err, context.Canceled) {
				t.Fatal(added, err)
			}
			unchanged(t, index, before)
			unchanged(t, filepath.Join(dir, "existing", "Override", "demo.tga"), pixel)
			want := 2 // index and the previously installed add-on
			if reason != "cancelled" {
				unchanged(t, userFile, []byte("mine"))
				contents, err := os.ReadDir(filepath.Dir(userFile))
				check(t, err)
				if len(contents) != 1 {
					t.Fatal("added files to the user's folder", contents)
				}
				want++
			}
			files, err := os.ReadDir(dir)
			check(t, err)
			if len(files) != want {
				t.Fatal("left partial add-ons or temporary folders", files)
			}
		})
	}
}
