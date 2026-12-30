package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var restorationKeys = [][2]string{{"K1R_SWOOPCHECK", "Boolean"}, {"K1R_SWOOPTALK", "Boolean"}}
var restorationTable = string(k1rTableFixture(restorationKeys...))

// Only generated headers and placeholder files. Keep this copy outside
// both Steam installations and the launcher's managed directories.
func restorationCopy(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "KOTOR I — K1R")
	for _, file := range []string{"chitin.key", "modules/demo.rim", "streamwaves/room/voice.wav", "Movies/demo.bik", "Override/font.tga", "swkotor.exe"} {
		putTest(t, filepath.Join(dir, file), "synthetic")
	}
	putTest(t, filepath.Join(dir, "dialog.tlk"), string(syntheticTalk([]byte("Hello there"))))
	header := make([]byte, 200)
	copy(header, "MOD V1.0")
	putTest(t, filepath.Join(dir, "modules", "tar_m03ac.mod"), string(header))
	putTest(t, filepath.Join(dir, "Override", "globalcat.2da"), restorationTable)
	return dir
}

func TestK1RSeparateCopy(t *testing.T) {
	setup, o := testInstaller(t)
	record := installTest(t, setup, o)
	s, err := loadSession(setup.root, record)
	testOK(t, err)
	dir := restorationCopy(t)
	before := snapshotTest(t, dir)
	testOK(t, s.checkK1R(dir))
	if s.checkK1R(o.K1) == nil {
		t.Fatal("accepted primary game directory")
	}
	// The test install itself has no K1R markers. Also try declaring a
	// known-valid copy to be the original or the localization directory,
	// so these checks cannot pass merely because a marker was missing.
	primary := s
	primary.base.K1 = dir
	if primary.checkK1R(dir) == nil {
		t.Fatal("accepted K1R files in the primary game directory")
	}
	localized := s
	localized.p.RussianK1 = dir
	if localized.checkK1R(dir) == nil {
		t.Fatal("accepted the selected localization directory")
	}
	unchangedTest(t, dir, before)
}

func TestK1RRejectInvalidCopy(t *testing.T) {
	setup, o := testInstaller(t)
	record := installTest(t, setup, o)
	s, err := loadSession(setup.root, record)
	testOK(t, err)
	for _, tc := range []struct {
		name, file string
		contents   string
	}{
		{"missing game data", "chitin.key", ""},
		{"missing module", "modules/tar_m03ac.mod", ""},
		{"missing table", "Override/globalcat.2da", ""},
		{"no K1R markers", "Override/globalcat.2da", "2DA V2.0\n\n\tName\tType\n0\tDEMO\tBoolean\n"},
		{"mixed with K1CP", "Override/globalcat.2da", string(k1rTableFixture(append(restorationKeys, [2]string{"K1CP_XOR_SPAWNED", "Boolean"})...))},
		{"Cyrillic CP1251", "dialog.tlk", string(syntheticTalk([]byte{0xcf, 0xf0, 0xe8, 0xe2, 0xe5, 0xf2}))},
		{"Cyrillic UTF8", "dialog.tlk", string(syntheticTalk([]byte("Привет")))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := restorationCopy(t)
			path := filepath.Join(dir, tc.file)
			if tc.contents == "" {
				testOK(t, os.Remove(path))
			} else {
				putTest(t, path, tc.contents)
			}
			before := snapshotTest(t, dir)
			if s.checkK1R(dir) == nil {
				t.Fatal("accepted incompatible restoration copy")
			}
			unchangedTest(t, dir, before)
		})
	}
}

func TestK1RProfileAndSaves(t *testing.T) {
	setup, o := testInstaller(t)
	record := installTest(t, setup, o)
	s, err := loadSession(setup.root, record)
	testOK(t, err)
	s.p.K1RPath = restorationCopy(t)
	s.p.UseOverride = false
	t.Setenv("KJK_SAVES", filepath.Join(s.root, "ambient"))
	t.Setenv("KJK_KOTOR1", o.K2)
	check := func(game, saves string, override bool) {
		t.Helper()
		if got := s.effective(); got.K1 != game || got.K2 != o.K2 {
			t.Fatalf("effective game roots %q and %q", got.K1, got.K2)
		}
		profile, err := s.layers("")
		testOK(t, err)
		flag := "false"
		if override {
			flag = "true"
		}
		if !strings.Contains(profile, "name = \"override\"\nenabled = "+flag) || !strings.Contains(profile, "name = \"workshop\"\nenabled = false") {
			t.Fatalf("unexpected layers %s", profile)
		}
		// Inspect the child environment only. The test never executes KJK.
		env := s.command(context.Background(), "--help").Env
		for key, want := range map[string]string{
			"KJK_SAVES": filepath.Join(s.root, "User", saves), "KJK_KOTOR1": game, "KJK_KOTOR2": o.K2,
		} {
			var values []string
			for _, v := range env {
				name, value, ok := strings.Cut(v, "=")
				if ok && strings.EqualFold(name, key) {
					values = append(values, value)
				}
			}
			if len(values) != 1 || values[0] != want {
				t.Fatalf("%s = %q, want exactly one %q", key, values, want)
			}
		}
	}
	check(o.K1, "saves", false)
	s.p.K1R = true
	check(s.p.K1RPath, "saves-k1r", true)
	s.p.K1R = false
	check(o.K1, "saves", false)
}
