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

func TestLookOrderAndActivePacks(t *testing.T) {
	root := t.TempDir()
	builtins := []Pack{{"haze", "App/Mods/haze"}}
	write(t, filepath.Join(root, builtins[0].Path, "Looks", "DAN_M13.TOML"), []byte("# built in"))
	for _, id := range []string{"alpha", "beta"} {
		src := archive(t, map[string]string{
			"mod.toml":           manifest(id),
			"looks/dan_m13.toml": "# " + id,
			"areas/dan_m13.toml": "# independent area",
		})
		_, err := Import(root, src)
		check(t, err)
	}
	report := func(want string) {
		t.Helper()
		got, err := OverlapReport(context.Background(), root, true, builtins)
		check(t, err)
		if want == "" {
			if strings.Contains(got, "looks") || strings.Contains(got, "→") {
				t.Fatal(got)
			}
			return
		}
		if !strings.Contains(got, "Общих файлов в looks — 1.") || !strings.Contains(got, "последнего пакета целиком") ||
			strings.Count(got, "looks/dan_m13.toml") != 1 || !strings.Contains(got, "looks/dan_m13.toml · "+want) {
			t.Fatal(got)
		}
	}
	report("haze → alpha → beta")
	check(t, Move(root, "beta", -1))
	report("haze → beta → alpha")
	check(t, SetEnabled(root, "beta", false))
	report("haze → alpha")
	check(t, SetEnabled(root, "alpha", false))
	report("")
}

func TestLookReportPreservesOverridesAndRecords(t *testing.T) {
	root := t.TempDir()
	packs := []Pack{{"first", "a"}, {"second", "b"}, {"third", "c"}, {"last", "d"}}
	for _, pack := range packs {
		dir := filepath.Join(root, pack.Path)
		for i := range 7 {
			write(t, filepath.Join(dir, "looks", fmt.Sprintf("area%d.toml", i)), []byte("# name only"))
		}
		for _, path := range []string{"looks/nested/other.toml", "looks/.toml", "looks/other.toml.bak", "maps/other.toml"} {
			write(t, filepath.Join(dir, path), nil)
		}
		write(t, filepath.Join(dir, "records", "edit.rec.toml"), []byte(singleCell))
		write(t, filepath.Join(dir, "Override", "objects.2da"), []byte("fixture"))
	}
	report, err := OverlapReport(context.Background(), root, true, packs)
	check(t, err)
	for _, want := range []string{
		"Override — 1.", "records — 1. Общих — 1.", "objects.2da (Override и records)",
		"objects / crate / locked · first → second", "Общих файлов в looks — 7.",
		"looks/area0.toml · first → … → last", "Ещё 3.",
	} {
		if !strings.Contains(report, want) {
			t.Errorf("missing %q in %s", want, report)
		}
	}
	if strings.Count(report, "• looks/") != 4 || strings.Contains(report, "area4.toml") {
		t.Fatal(report)
	}
}

func TestLookPreset(t *testing.T) {
	root, src := t.TempDir(), folder(t, "sl-panels")
	write(t, filepath.Join(src, "looks", "end_m01aa.toml"), nil)
	write(t, filepath.Join(root, "App/ship/looks/end_m01aa.toml"), nil)
	check(t, InstallCatalog(root, src, "sl-panels", "1.0.0", false))
	for _, full := range []bool{false, true} {
		got, err := OverlapReport(context.Background(), root, full, []Pack{{"ship", "App/ship"}})
		check(t, err)
		if strings.Contains(got, "ship → sl-panels") != full || strings.Contains(got, "looks") != full {
			t.Fatal(got)
		}
	}
}

func TestLookScanCancellationAndReplacement(t *testing.T) {
	root := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var scan lookScan
	if err := scan.read(ctx, root, Pack{"test", "missing"}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	other := t.TempDir()
	info, err := os.Lstat(other)
	check(t, err)
	if _, err := lookEntries(root, info); err == nil {
		t.Fatal("accepted a different directory")
	}
	write(t, filepath.Join(root, "test", "looks"), nil)
	if report, err := OverlapReport(context.Background(), root, true, []Pack{{"test", "test"}}); err == nil || report != "" {
		t.Fatal("accepted a file in place of the looks directory", err, report)
	}
}

func TestLookScanRejectsLinks(t *testing.T) {
	for _, target := range []string{"App", "App/addon", "App/addon/looks", "App/addon/looks/map.toml"} {
		root := t.TempDir()
		write(t, filepath.Join(root, "other/App/addon/looks/map.toml"), nil)
		dst := filepath.Join(root, target)
		check(t, os.MkdirAll(filepath.Dir(dst), 0755))
		if err := os.Symlink(filepath.Join(root, "other", target), dst); err != nil {
			t.Skip(err)
		}
		if got, err := OverlapReport(context.Background(), root, true, []Pack{{"addon", "App/addon"}}); err == nil || got != "" {
			t.Fatal(target, err, got)
		}
	}
}
