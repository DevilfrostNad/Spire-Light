package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"spirelight/community"
	"spirelight/feed"
	"spirelight/mods"
	"spirelight/translation"
	"strings"
	"testing"
)

func TestBundleUpgradeKeepsControlSettings(t *testing.T) {
	setup, o := testInstaller(t)
	record := installTest(t, setup, o)
	record.Version = "1.1.0"
	testOK(t, writeRecord(setup.root, record))
	s, err := loadSession(setup.root, record)
	testOK(t, err)
	s.p.AutoInstall = true
	s.p.Haze = false
	s.p.Preset = "lite"
	s.settings["display.lighting"] = "baked"
	s.settings["display.ssr"] = "off"
	testOK(t, s.store(""))
	testOK(t, setup.upgrade(record))
	now, err := readRecord(setup.root)
	testOK(t, err)
	after, err := loadSession(setup.root, now)
	testOK(t, err)
	if now.Version != version || now.Preset != "lite" || !after.p.AutoInstall || after.p.Haze || after.settings["display.lighting"] != "baked" || after.settings["display.ssr"] != "off" {
		t.Fatal(after.p, after.settings)
	}
}
func TestUpgradePreservesActiveGameSettings(t *testing.T) {
	setup, o := testInstaller(t)
	record := installTest(t, setup, o)
	path := filepath.Join(setup.root, configPath)
	// The profile can point to an isolated translation, restoration or
	// custom game. The staging check still needs the two installer paths.
	const active = `{
  "mods.profile.k1":"spire-session",
  "install.k1":"separate K1",
  "install.tsl":"separate K2",
  "key.photo_mode":"F6",
  "display.frame_limit":"60",
  "game.combat_mode":"ja"
}
`
	putTest(t, path, active)
	putTest(t, filepath.Join(setup.root, runPath), "private session")
	checked := false
	setup.inspect = func(stage string, i installation) error {
		var values map[string]string
		testOK(t, json.Unmarshal([]byte(readTest(t, filepath.Join(stage, configPath))), &values))
		if stage == setup.root || values["mods.profile.k1"] != "spire-light" || values["install.k1"] != o.K1 || values["install.tsl"] != o.K2 {
			t.Fatal("validation did not use the isolated base profile")
		}
		checked = true
		return nil
	}
	testOK(t, setup.upgrade(record))
	if !checked || readTest(t, path) != active || readTest(t, filepath.Join(setup.root, runPath)) != "private session" {
		t.Fatal("upgrade replaced the active game settings or profile")
	}
}

func TestAutomaticScope(t *testing.T) {
	p := preferences{}
	r := updateReport{app: feed.Release{Version: "1.3.0", Newer: true}, engine: feed.Release{Newer: true}, packages: map[string]community.Release{"jc": {Version: "1.5.0"}}, ru: translation.Release{Version: "1.2", SHA256: strings.Repeat("a", 64)}}
	if r.count(p) != 1 {
		t.Fatal("uninstalled items auto-selected")
	}
	r.local = map[string]mods.Entry{"sl-jc-uniform": {Version: "1.4.0", Enabled: false}}
	p.Archive = "1.0"
	p.ArchiveSHA = strings.Repeat("b", 64)
	if r.count(p) != 3 {
		t.Fatal("missing updates")
	}
	p.ArchiveSHA = r.ru.SHA256
	if r.count(p) != 2 {
		t.Fatal("re-downloading same bytes")
	}
	p.Archive = "1.3"
	p.ArchiveSHA = strings.Repeat("d", 64)
	if r.count(p) != 2 {
		t.Fatal("downgrade")
	}
}
func TestDownloadDoesNotClaimInstallation(t *testing.T) {
	setup, o := testInstaller(t)
	i := installTest(t, setup, o)
	s, e := loadSession(setup.root, i)
	testOK(t, e)
	b := "example"
	r := translation.Release{Version: "1.0", SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(b))), Size: int64(len(b))}
	file := ruFile(s.root, r.SHA256)
	putTest(t, file, b)
	testOK(t, receiveRU(context.Background(), &s, r, nil))
	if s.p.ArchiveSHA != r.SHA256 || s.p.Confirmed != "" || s.p.Russian {
		t.Fatal(s.p)
	}
	if confirmLanguage(&s) == nil {
		t.Fatal("no folder")
	}
	if ruFile(s.root, strings.Repeat("../", 22)) != "" {
		t.Fatal("invalid filename")
	}
	testOK(t, os.WriteFile(file, []byte("altered"), 0600))
	if receiveRU(context.Background(), &s, r, nil) == nil {
		t.Fatal("modified file accepted")
	}
	if readTest(t, filepath.Join(s.root, archiveDir, filepath.Base(file))) != "altered" {
		t.Fatal("modified file replaced")
	}
}
