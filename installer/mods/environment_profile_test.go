package mods

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnvironmentProfileLookOrder(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "User", "Addons")
	ctx := context.Background()
	edit := func(n int, save bool) error {
		t.Helper()
		return EditProfile(ctx, root, n, slot(t, root, n), save)
	}

	// Slot 1 predates all three add-ons. In slot 2 the third-party look
	// follows both local packs and wins only on Korriban.
	check(t, edit(1, true))
	_, err := AddValleyHaze(root)
	check(t, err)
	_, err = AddDuneHaze(root)
	check(t, err)
	const other = "custom-valley"
	const look = "# alternate valley look\n"
	_, err = Import(root, archive(t, map[string]string{
		"mod.toml":              manifest(other),
		"looks/KORR_M36AA.TOML": look,
	}))
	check(t, err)
	check(t, edit(2, true))

	// Slot 3 restores the local valley look and disables Tatooine.
	check(t, Move(root, ValleyID, 1))
	check(t, Move(root, ValleyID, 1))
	check(t, SetEnabled(root, DunesID, false))
	check(t, edit(3, true))

	for _, tc := range []struct {
		slot  int
		full  bool
		ids   []string
		order string
	}{
		{2, true, []string{ValleyID, DunesID, other}, ValleyID + " → " + other},
		{1, true, nil, ""},
		{3, false, []string{other, ValleyID}, other + " → " + ValleyID},
		{2, false, []string{ValleyID, DunesID, other}, ValleyID + " → " + other},
	} {
		check(t, edit(tc.slot, false))
		layers, err := LayersWithStockMaterials(root, tc.full, true, true)
		check(t, err)
		if strings.Count(layers, "[[layers]]") != len(tc.ids) {
			t.Fatalf("profile %d: unexpected layers %q", tc.slot, layers)
		}
		rest := layers
		for _, id := range tc.ids {
			// Paths are relative to User/profiles/spire-session.toml.
			want := fmt.Sprintf("name = %q\npath = %q\nenabled = true", id, "../Addons/"+id)
			var found bool
			_, rest, found = strings.Cut(rest, want)
			if !found {
				t.Fatalf("profile %d: missing or misplaced %s in %q", tc.slot, id, layers)
			}
		}
		report, err := OverlapReport(ctx, root, tc.full, nil)
		check(t, err)
		if tc.order == "" {
			if layers != "" || strings.Contains(report, "looks") {
				t.Fatalf("empty profile retained an environment: %q, %s", layers, report)
			}
		} else if strings.Count(report, "• looks/") != 1 || !strings.Contains(report, "looks/korr_m36aa.toml · "+tc.order) {
			t.Fatalf("profile %d: wrong look priority in %s", tc.slot, report)
		}
		unchanged(t, filepath.Join(dir, ValleyID, "looks", "korr_m36aa.toml"), valleyLook)
		unchanged(t, filepath.Join(dir, DunesID, "looks", "tat_m18aa.toml"), dunesLook)
		unchanged(t, filepath.Join(dir, other, "looks", "KORR_M36AA.TOML"), []byte(look))
	}

	// A missing local package must not prevent switching to the empty slot.
	// Applying a slot that needs it must leave the empty selection intact.
	check(t, os.Rename(filepath.Join(dir, ValleyID), filepath.Join(root, "unavailable")))
	check(t, edit(1, false))
	index := filepath.Join(dir, indexName)
	before, err := os.ReadFile(index)
	check(t, err)
	rejected(t, edit(2, false))
	unchanged(t, index, before)
	if layers, err := Layers(root); err != nil || layers != "" {
		t.Fatal("empty selection lost", layers, err)
	}
}
