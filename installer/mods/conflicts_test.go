package mods

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func TestNexusConflictsAndActivation(t *testing.T) {
	root := t.TempDir()
	stars := archive(t, map[string]string{"lsp_stars02.tga": string(pixel)})
	native := folder(t, "night")
	write(t, filepath.Join(native, "Override", "LSP_STARS02.TPC"), nexusTestTPC())
	local, err := Import(root, native)
	check(t, err)
	loadStars := func() (Entry, error) { return ImportNexus(context.Background(), root, stars, 41, nil) }
	_, err = loadStars()
	if err == nil || !strings.Contains(err.Error(), local.Name) {
		t.Fatalf("no TGA / TPC conflict: %v", err)
	}
	check(t, SetEnabled(root, local.ID, false))
	nx, err := loadStars()
	check(t, err)
	if !nx.IsNexus() {
		t.Fatal(nx)
	}
	rejected(t, SetEnabled(root, local.ID, true))
	_, err = loadStars()
	rejected(t, err)
	check(t, SetEnabled(root, nx.ID, false))
	check(t, SetEnabled(root, local.ID, true))
	rejected(t, SetEnabled(root, nx.ID, true))
	check(t, Remove(root, local.ID))
	check(t, SetEnabled(root, nx.ID, true))
	_, err = Import(root, native)
	rejected(t, err)
	managed, err := Catalog(root)
	check(t, err)
	if len(managed) != 0 {
		t.Fatal("local packs must not be updated over the network")
	}
	_, err = Layers(root)
	check(t, err)
}

func TestNexusNeverImportsEndarSpireOrScripts(t *testing.T) {
	for _, name := range []string{"LHR_floor_n.tga", "script.ncs", "Override/patch.2da", "dialog.tlk", "modules/end_m01aa.mod", "tools/install.exe", "mod.toml", "data.rar", "scene.are"} {
		noNexusImport(t, 41, map[string]string{"lsp_nebula01.tga": string(pixel), name: string(pixel)})
	}
}

func TestK1RTableConflict(t *testing.T) {
	root := t.TempDir()
	src := folder(t, "duplicate-table")
	write(t, filepath.Join(src, "Override", "GLOBALCAT.2da"), []byte("table"))
	e, err := Import(root, src)
	check(t, err)
	rejected(t, CheckRestoration(root))
	check(t, SetEnabled(root, e.ID, false))
	check(t, CheckRestoration(root))
}
