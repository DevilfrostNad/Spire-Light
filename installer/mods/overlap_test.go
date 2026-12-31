package mods

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOverlapResourcesAndOrder(t *testing.T) {
	root := t.TempDir()
	base := []Pack{{"characters", "User/Characters"}}
	for _, name := range []string{"Drd.tga", "drd.txi", "drd.mdl", "drd.mdx"} {
		write(t, filepath.Join(root, base[0].Path, "Override", name), pixel)
	}
	report := func(n int) string {
		s, err := OverlapReport(context.Background(), root, true, base)
		check(t, err)
		if !strings.Contains(s, fmt.Sprintf("Override — %d.", n)) {
			t.Fatal(s)
		}
		return s
	}
	report(0)
	for _, id := range []string{"pack-a", "pack-b"} {
		src := folder(t, id)
		write(t, filepath.Join(src, "Override", "DRD.TPC"), nexusTestTPC())
		write(t, filepath.Join(src, "Override", "DrD.MDX"), []byte("fixture"))
		_, err := Import(root, src)
		check(t, err)
	}
	before, err := Layers(root)
	check(t, err)
	index := filepath.Join(root, "User", "Addons", indexName)
	unchangedIndex, err := os.ReadFile(index)
	check(t, err)
	// The two imported packs also share demo.tga.
	first := report(3)
	if !strings.Contains(first, "characters / Drd.tga  →  pack-a / DRD.TPC") || !strings.Contains(first, "pack-a / demo.tga  →  pack-b / demo.tga") {
		t.Fatal(first)
	}
	unchanged(t, index, unchangedIndex)
	after, err := Layers(root)
	check(t, err)
	if before != after || report(3) != first {
		t.Fatal("order changed")
	}
	check(t, Move(root, "pack-b", -1))
	if !strings.Contains(report(3), "pack-b / demo.tga  →  pack-a / demo.tga") {
		t.Fatal("stale order")
	}
	check(t, SetEnabled(root, "pack-b", false))
	if strings.Contains(report(2), "pack-b") {
		t.Fatal("disabled entry")
	}
	check(t, SetEnabled(root, "pack-a", false))
	report(0)
}

func TestOverlapLimitsAndPreset(t *testing.T) {
	root := t.TempDir()
	src := folder(t, "sl-panels")
	base := []Pack{{"demo", "App/Demo"}}
	for i := range 10 {
		name := fmt.Sprintf("x%d.tga", i)
		write(t, filepath.Join(root, "App/Demo/Override", name), pixel)
		write(t, filepath.Join(src, "Override", name), pixel)
	}
	check(t, InstallCatalog(root, src, "sl-panels", "1.0.0", false))
	for _, full := range []bool{false, true} {
		report, err := OverlapReport(context.Background(), root, full, base)
		check(t, err)
		profile, err := LayersFor(root, full)
		check(t, err)
		if strings.Contains(profile, "sl-panels") != full || strings.Contains(report, "Ещё 4.") != full || strings.Contains(report, "x6.tga") {
			t.Fatal(report)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if s, err := OverlapReport(ctx, root, true, nil); !errors.Is(err, context.Canceled) || s != "" {
		t.Fatal(s, err)
	}
	for _, path := range []string{"../outside", "missing"} {
		s, err := OverlapReport(context.Background(), root, true, []Pack{{"bad", path}})
		if err == nil || s != "" {
			t.Fatal(s, err)
		}
	}
}
