package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"spirelight/mods"
)

// Start with a synthetic older App, including a different player and launcher.
// The first attempt rolls back inside the test process. Only the successful
// retry uses the built updater and its private --after-update launcher.
func TestUpgradeSetupEXE(t *testing.T) {
	exe := os.Getenv("SPIRE_SETUP_EXE")
	if exe == "" || filepath.Base(exe) == "Test-Only-Stock.exe" {
		t.Skip("requires the built enhanced setup")
	}
	if !filepath.IsAbs(exe) || filepath.Base(exe) != "Spire-Light-Setup-"+version+"-x64.exe" {
		t.Fatal("expected the absolute path to this version's setup")
	}
	st, err := os.Lstat(exe)
	testOK(t, err)
	if !st.Mode().IsRegular() || reparse(st) {
		t.Fatal("setup must be a regular file")
	}
	s, o := testInstaller(t)
	local := filepath.Join(filepath.Dir(s.root), "Локальные данные")
	s.root = filepath.Join(local, "SpireLight")
	temp := t.TempDir()
	for _, k := range []string{"TEMP", "TMP", "TMPDIR"} {
		t.Setenv(k, temp)
	}
	old := installTest(t, s, o)
	old.Version = "1.1.0"
	testOK(t, writeRecord(s.root, old))
	state, err := loadSession(s.root, old)
	testOK(t, err)
	state.p.AutoCheck, state.p.AutoInstall = false, false
	state.p.Ship, state.p.Haze, state.p.Preset = false, false, "lite"
	state.settings["key.photo_mode"] = "F6"
	state.settings["display.frame_limit"] = "40"
	state.settings["mods.profile.k1"] = "spire-session"

	source := t.TempDir()
	putTest(t, filepath.Join(source, "mod.toml"), `[mod]
id="upgrade-test"
name="Upgrade Test"
version="1.0.0"
game="k1"
engine_api="0.4"
tier=1
[capabilities]
assets=true
`)
	pixel := make([]byte, 21)
	pixel[2], pixel[12], pixel[14], pixel[16], pixel[20] = 2, 1, 1, 24, 127
	putTest(t, filepath.Join(source, "Override", "test.tga"), string(pixel))
	entry, err := mods.Import(s.root, source)
	testOK(t, err)
	layers, err := state.addonLayers()
	testOK(t, err)
	if !entry.Enabled || !strings.Contains(layers, entry.ID) {
		t.Fatal("fixture add-on is inactive")
	}
	profile, err := state.layers(layers)
	testOK(t, err)
	testOK(t, state.store(profile))
	putTest(t, filepath.Join(s.root, "User/saves/slot/save.kjkv"), "classic")
	putTest(t, filepath.Join(s.root, k1rSaves, "slot/save.kjkv"), "restoration")

	// A lock on the second part forces rollback after the base profile has
	// been replaced. The synthetic installer reports errors without a dialog.
	before := snapshotTest(t, s.root)
	prefs := filepath.Join(s.root, prefsPath)
	err = withInstallerLock(prefs, func() error { return s.upgrade(old) })
	var move *os.LinkError
	if !errors.As(err, &move) || !strings.EqualFold(move.Old, prefs) {
		t.Fatalf("expected the locked preferences move to fail, got %v", err)
	}
	unchangedTest(t, s.root, before)
	if t.Failed() {
		return
	}

	user := filepath.Join(s.root, "User")
	want := snapshotTest(t, user)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	smokeHandoff(t, ctx, exe, local, s.root, old)
	now, err := readRecord(s.root)
	testOK(t, err)
	testOK(t, trusted(s.root, now))
	testOK(t, checkProfile(s.root, now))
	if now.PlayerSHA == old.PlayerSHA || now.Shortcut || now.K1 != o.K1 || now.K2 != o.K2 {
		t.Fatal("expected a new engine with the original game paths and no shortcut")
	}
	missingTest(t, filepath.Join(s.root, pendingUpgrade))
	// Only the installer-owned base profile changes from full to lite.
	want[filepath.FromSlash(strings.TrimPrefix(profilePath, "User/"))] = now.profile()
	unchangedTest(t, user, want)
	next, err := loadSession(s.root, now)
	testOK(t, err)
	active, err := next.addonLayers()
	testOK(t, err)
	if active != layers || next.p.AutoCheck || next.p.AutoInstall {
		t.Fatal("updater changed the active add-on or update preferences")
	}
}
