package mods

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalPassageLight(t *testing.T) {
	root := t.TempDir()
	_, err := AddContainerSounds(root)
	check(t, err)
	item, err := AddPassageLight(root)
	check(t, err)
	if item.ID != PassageID || !item.Enabled || item.Version != "0.1.0" {
		t.Fatal(item)
	}
	// Both files match the standalone dim archive tested on Taris.
	dir := filepath.Join(root, "User", "Addons", PassageID)
	for name, pin := range map[string]string{
		"mod.toml":                      "c1c5bf23b5b5ebb3e095a339e27d9a7729c380dc8208e64e0ebdfb860b065fb7",
		"Override/m04aa_04a_a0002i.tga": "8262013e6f5f3a67218cc98d14ede3a1d810a7eaa54088f0d43606015507ef8b",
	} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		check(t, err)
		if fmt.Sprintf("%x", sha256.Sum256(data)) != pin {
			t.Fatal(name)
		}
	}
	if remote, err := Catalog(root); err != nil || len(remote) != 0 {
		t.Fatal(remote, err)
	}
	report, err := OverlapReport(context.Background(), root, true, nil)
	check(t, err)
	if !strings.Contains(report, "Общих — 0.") || strings.Contains(report, "неполная") {
		t.Fatal(report)
	}
	for _, full := range []bool{false, true} {
		layers, err := LayersFor(root, full)
		check(t, err)
		if !strings.Contains(layers, "../Addons/"+PassageID) || !strings.Contains(layers, "../Addons/"+ContainerID) {
			t.Fatal(layers)
		}
	}
	check(t, SetEnabled(root, PassageID, false))
	_, err = AddPassageLight(root)
	rejected(t, err)
	layers, err := Layers(root)
	check(t, err)
	if strings.Contains(layers, PassageID) || !strings.Contains(layers, ContainerID) {
		t.Fatal(layers)
	}
	check(t, Remove(root, PassageID))
	_, err = AddPassageLight(root)
	check(t, err)
	check(t, os.WriteFile(filepath.Join(dir, "Override", "m04aa_04a_a0002i.tga"), pixel, 0600))
	if _, err := Layers(root); err == nil {
		t.Fatal("modified local pack accepted")
	}
}

func TestLocalPassagePreservesManualID(t *testing.T) {
	root := t.TempDir()
	item, err := Import(root, folder(t, PassageID))
	check(t, err)
	_, err = AddPassageLight(root)
	rejected(t, err)
	rows, err := List(root)
	check(t, err)
	if len(rows) != 1 || rows[0] != item {
		t.Fatal(rows)
	}
	unchanged(t, filepath.Join(root, "User", "Addons", PassageID, "Override", "demo.tga"), pixel)
}
