package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"spirelight/community"
	"spirelight/mods"
)

// Opt-in transport and packaging check. The launcher fetches the same
// public ZIPs as its catalog. No game or external program is executed.
func TestLiveCatalogProfiles(t *testing.T) {
	if os.Getenv("SPIRE_TEST_CATALOG") != "1" {
		t.Skip("requires live GitHub catalog access")
	}
	ctx, stop := context.WithTimeout(context.Background(), 4*time.Minute)
	defer stop()
	s := session{root: t.TempDir()}
	set := func(slot int, save bool) {
		t.Helper()
		info, err := mods.ProfileStatus(s.root, slot)
		testOK(t, err)
		testOK(t, mods.EditProfile(ctx, s.root, slot, info, save))
	}
	set(1, true)
	releases, err := community.Supplements(ctx)
	testOK(t, err)
	jc, err := community.Check(ctx, "jc")
	testOK(t, err)
	releases["jc"] = jc
	for _, item := range offerings {
		rel := releases[item.key]
		if rel.Version == "" {
			t.Fatal("missing catalog release", item.key)
		}
		t.Log(item.id, rel.Version, rel.SHA256, rel.Size)
		testOK(t, installRemote(ctx, s, item, rel, false, func(int, string) {}))
		if item.key == "jc" {
			set(2, true)
		}
	}
	local, err := mods.Catalog(s.root)
	testOK(t, err)
	if len(local) != len(offerings) {
		t.Fatal(local)
	}
	set(3, true)
	for _, tc := range []struct{ slot, count int }{{1, 0}, {2, 1}, {3, 3}} {
		set(tc.slot, false)
		path, err := mods.VerifiedCatalogPath(s.root, uniformID)
		testOK(t, err)
		for _, name := range []string{"spire-manifest.json", "Override/n_repsold.mdl", "Override/n_repsold.mdx", "Override/n_repsold_f.mdl", "Override/n_repsold_f.mdx", "Override/n_repsold_f01.tpc"} {
			_, err := os.Stat(filepath.Join(path, name))
			testOK(t, err)
		}
		entries, err := mods.List(s.root)
		testOK(t, err)
		if len(entries) != len(offerings) {
			t.Fatal(entries)
		}
		for n, item := range entries {
			if item.ID != offerings[n].id || item.Enabled != (n < tc.count) {
				t.Fatal(tc, entries)
			}
			if _, err := os.Stat(filepath.Join(s.root, "User", "Addons", item.ID, "mod.toml")); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := mods.Layers(s.root); err != nil {
			t.Fatal(err)
		}
	}
}
