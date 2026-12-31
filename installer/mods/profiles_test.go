package mods

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func slot(t *testing.T, root string, n int) ProfileInfo {
	t.Helper()
	info, err := ProfileStatus(root, n)
	check(t, err)
	return info
}
func TestProfileRoundTrip(t *testing.T) {
	root := t.TempDir()
	ctx := context.Background()
	empty := slot(t, root, 1)
	if empty.Present {
		t.Fatal(empty)
	}
	rejected(t, EditProfile(ctx, root, 1, empty, false))
	if _, err := os.Stat(filepath.Join(root, "User")); !os.IsNotExist(err) {
		t.Fatal("read created files")
	}
	check(t, EditProfile(ctx, root, 1, empty, true))
	if info := slot(t, root, 1); !info.Present || info.Count != 0 {
		t.Fatal(info)
	}
	for _, id := range []string{"left", "right"} {
		_, err := Import(root, folder(t, id))
		check(t, err)
	}
	first, err := Layers(root)
	check(t, err)
	check(t, EditProfile(ctx, root, 2, slot(t, root, 2), true))
	check(t, Move(root, "left", 1))
	second, err := Layers(root)
	check(t, err)
	check(t, EditProfile(ctx, root, 3, slot(t, root, 3), true))
	if second == first || !strings.Contains(second, "right") {
		t.Fatal(second)
	}
	check(t, SetEnabled(root, "left", false))
	_, err = Import(root, folder(t, "late"))
	check(t, err)
	for n, want := range []string{"", first, second} {
		check(t, EditProfile(ctx, root, n+1, slot(t, root, n+1), false))
		got, err := Layers(root)
		check(t, err)
		if got != want {
			t.Fatalf("profile %d %q", n+1, got)
		}
		items, err := List(root)
		check(t, err)
		if len(items) != 3 || items[2].Enabled || items[2].ID != "late" {
			t.Fatal(items)
		}
	}
	unchanged(t, filepath.Join(root, "User", "Addons", "late", "Override", "demo.tga"), pixel)
}

func TestProfileRefusesStaleOrReplacedPackage(t *testing.T) {
	root := t.TempDir()
	ctx := context.Background()
	dir := filepath.Join(root, "User", "Addons")
	_, err := Import(root, folder(t, "abc"))
	check(t, err)
	_, err = Import(root, folder(t, "def"))
	check(t, err)
	check(t, EditProfile(ctx, root, 1, ProfileInfo{}, true))
	saved := slot(t, root, 1)
	check(t, SetEnabled(root, "abc", false))
	check(t, Remove(root, "def"))
	rejected(t, EditProfile(ctx, root, 1, saved, false))
	src := folder(t, "def")
	write(t, filepath.Join(src, "Override", "new.tga"), pixel)
	_, err = Import(root, src)
	check(t, err)
	before, err := os.ReadFile(filepath.Join(dir, indexName))
	check(t, err)
	rejected(t, EditProfile(ctx, root, 1, saved, false))
	unchanged(t, filepath.Join(dir, indexName), before)
	check(t, EditProfile(ctx, root, 1, saved, true))
	for _, save := range []bool{false, true} {
		rejected(t, EditProfile(ctx, root, 1, saved, save))
	}
	now := slot(t, root, 1)
	if now.Count != 1 {
		t.Fatal(now)
	}
	write(t, filepath.Join(dir, "def", "Override", "changed.tga"), pixel)
	for _, save := range []bool{false, true} {
		rejected(t, EditProfile(ctx, root, 1, now, save))
	}
	if slot(t, root, 1) != now {
		t.Fatal("replaced slot on error")
	}
	unchanged(t, filepath.Join(dir, indexName), before)
}

func TestRejectInvalidProfile(t *testing.T) {
	root := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	rejected(t, EditProfile(ctx, root, 1, ProfileInfo{}, true))
	for _, bad := range []int{-1, 0, ProfileCount + 1} {
		_, err := ProfileStatus(root, bad)
		rejected(t, err)
		rejected(t, EditProfile(context.Background(), root, bad, ProfileInfo{}, true))
	}
	file := filepath.Join(root, "User", "Addons", profileName(1))
	for _, bad := range []string{"null", "{}", "[]", `{"Format":"spire-addons-v1","Enabled":null}`, `{"Format":"spire-addons-v1","Enabled":[],"unknown":1}`, `{"Format":"spire-addons-v1","Enabled":[{"ID":"../test"}]}`} {
		write(t, file, []byte(bad))
		_, err := ProfileStatus(root, 1)
		rejected(t, err)
		rejected(t, EditProfile(context.Background(), root, 1, ProfileInfo{}, true))
		unchanged(t, file, []byte(bad))
	}
}

func TestProfileCannotEnableConflictingNexusPair(t *testing.T) {
	root := t.TempDir()
	ctx := context.Background()
	src := folder(t, "night")
	write(t, filepath.Join(src, "Override", "LSP_STARS02.TPC"), nexusTestTPC())
	entry, err := Import(root, src)
	check(t, err)
	check(t, SetEnabled(root, entry.ID, false))
	a := archive(t, map[string]string{"lsp_stars02.tga": string(pixel)})
	_, err = ImportNexus(ctx, root, a, 41, nil)
	check(t, err)
	dir := filepath.Join(root, "User", "Addons")
	c, err := load(dir)
	check(t, err)
	old, err := os.ReadFile(filepath.Join(dir, indexName))
	check(t, err)
	c.Items[0].Enabled = true
	for _, items := range [][]installed{c.Items, {c.Items[1], c.Items[0]}} {
		raw, err := json.Marshal(profile{Format: profileFormat, Enabled: items})
		check(t, err)
		write(t, filepath.Join(dir, profileName(2)), raw)
		rejected(t, EditProfile(ctx, root, 2, slot(t, root, 2), false))
		unchanged(t, filepath.Join(dir, indexName), old)
	}
}
