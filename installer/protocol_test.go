package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"spirelight/mods"
)

// Optional local integration test. Import into an isolated catalog and
// change only test copies. SPIRE_PROTOCOL_TPC_DIR can supply real 2x
// replacements. No character or game installation is needed.
func TestProtocolOriginalLayers(t *testing.T) {
	src := os.Getenv("SPIRE_TEXTURE_TEST_DIR")
	if src == "" {
		t.Skip("requires a local copy of Protocol Droid HD in droid/")
	}
	ctx := context.Background()
	s := session{root: t.TempDir()}
	entry, err := mods.Import(s.root, filepath.Join(src, "droid"))
	testOK(t, err)
	s.base.Models = true
	s.p.LocalModels, s.p.Characters = true, true
	slot, err := mods.ProfileStatus(s.root, 1)
	testOK(t, err)
	testOK(t, mods.EditProfile(ctx, s.root, 1, slot, true))
	saved, err := mods.ProfileStatus(s.root, 1)
	testOK(t, err)
	assert := func(active bool, expected string) {
		t.Helper()
		layers, err := s.addonLayers()
		testOK(t, err)
		report, err := s.overlapReport(ctx)
		testOK(t, err)
		if strings.Contains(layers, entry.ID) != active || !strings.Contains(report, expected) ||
			strings.Contains(report, "Protocol Droid HD на паузе") != strings.Contains(expected, "На паузе — 1.") {
			t.Fatalf("wanted active=%v / %q, got %s / %s", active, expected, layers, report)
		}
	}
	local := filepath.Join(s.root, localPack, "Override")
	testOK(t, os.MkdirAll(local, 0755))
	for i := 1; i <= 4; i++ {
		name := fmt.Sprintf("C_DrdProt0%d.tga", i)
		b, err := os.ReadFile(filepath.Join(src, "droid", name))
		testOK(t, err)
		testOK(t, os.WriteFile(filepath.Join(local, strings.ToUpper(name)), b, 0644))
		if i == 2 {
			assert(true, "C_DrdProt01, C_DrdProt02. Порядок")
		}
		tpc := strings.ToLower(strings.TrimSuffix(name, ".tga")) + ".tpc"
		data := []byte("different")
		if other := os.Getenv("SPIRE_PROTOCOL_TPC_DIR"); other != "" {
			data, err = os.ReadFile(filepath.Join(other, tpc))
			testOK(t, err)
		}
		putTest(t, filepath.Join(s.root, modelDir, "Override", tpc), string(data))
	}
	assert(false, "дополнений — 1. На паузе — 1.")
	s.p.LocalModels = false
	assert(true, "Полное совпадение TGA не подтверждено. Порядок загрузки сохранён")
	s.p.Characters = false
	assert(true, "дополнений — 1. На паузе — 0.")
	s.p.LocalModels, s.p.Characters = true, true
	fourth := filepath.Join(local, "C_DRDPROT04.TGA")
	flip := func(path string) {
		t.Helper()
		f, err := os.OpenFile(path, os.O_RDWR, 0)
		testOK(t, err)
		defer f.Close()
		var b [1]byte
		_, err = f.ReadAt(b[:], 0)
		testOK(t, err)
		b[0] ^= 1
		_, err = f.WriteAt(b[:], 0)
		testOK(t, err)
	}
	flip(fourth)
	assert(true, "Порядок загрузки сохранён")
	flip(fourth)
	assert(false, "дополнений — 1. На паузе — 1.")
	items, err := mods.List(s.root)
	testOK(t, err)
	current, err := mods.ProfileStatus(s.root, 1)
	testOK(t, err)
	if len(items) != 1 || items[0] != entry || current != saved || saved.Count != 1 {
		t.Fatal("automatic pause changed manual selection or saved profile")
	}
	testOK(t, mods.SetEnabled(s.root, entry.ID, false))
	assert(false, "дополнений — 1. На паузе — 0.")
	s.p.Characters = false
	assert(false, "дополнений — 0. На паузе — 0.")
	testOK(t, mods.SetEnabled(s.root, entry.ID, true))
	s.p.Characters = true
	flip(filepath.Join(s.root, "User", "Addons", entry.ID, "Override", "c_drdprot01.tga"))
	if report, err := s.overlapReport(ctx); err == nil || strings.Contains(report, "SHA-256 совпадают") {
		t.Fatalf("stale catalog treated as verified: %s, %v", report, err)
	}
	if _, err := s.addonLayers(); err == nil {
		t.Fatal("silently skipped a modified installed copy")
	}
}
