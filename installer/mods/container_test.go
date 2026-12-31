package mods

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalContainerSounds(t *testing.T) {
	root := t.TempDir()
	item, err := AddContainerSounds(root)
	check(t, err)
	if item.ID != ContainerID || item.Version != "0.1.0" || !item.Enabled {
		t.Fatal(item)
	}
	report, err := OverlapReport(context.Background(), root, true, nil)
	check(t, err)
	if !strings.Contains(report, "records — 2. Общих — 0.") || strings.Contains(report, "неполная") {
		t.Fatal(report)
	}
	if remote, err := Catalog(root); err != nil || len(remote) != 0 {
		t.Fatal(remote, err)
	}
	for _, full := range []bool{false, true} {
		layers, err := LayersFor(root, full)
		check(t, err)
		if !strings.Contains(layers, "../Addons/"+ContainerID) {
			t.Fatal(layers)
		}
	}
	check(t, SetEnabled(root, ContainerID, false))
	_, err = AddContainerSounds(root)
	rejected(t, err)
	if layers, err := Layers(root); err != nil || layers != "" {
		t.Fatal(layers, err)
	}
	check(t, Remove(root, ContainerID))
	_, err = AddContainerSounds(root)
	check(t, err)
	path := filepath.Join(root, "User", "Addons", ContainerID, "records", "containers.rec.toml")
	unchanged(t, path, containerRecords)
	check(t, os.WriteFile(path, []byte("altered"), 0600))
	if _, err := Layers(root); err == nil {
		t.Fatal("modified local pack accepted")
	}
}
func TestLocalContainerSoundsPreservesManualID(t *testing.T) {
	root := t.TempDir()
	item, err := Import(root, folder(t, ContainerID))
	check(t, err)
	_, err = AddContainerSounds(root)
	rejected(t, err)
	rows, err := List(root)
	check(t, err)
	if len(rows) != 1 || rows[0] != item {
		t.Fatal(rows)
	}
	unchanged(t, filepath.Join(root, "User", "Addons", ContainerID, "Override", "demo.tga"), pixel)
}
