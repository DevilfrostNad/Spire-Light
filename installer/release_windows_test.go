package main

import (
	"context"
	"os"
	"path/filepath"
	"spirelight/lighting"
	"spirelight/mods"
	"strings"
	"testing"
)

// The smoke test is opt-in. It uses only an already verified embedded player,
// fake game directory entries and a throwaway profile. No game is launched.
func TestPackagedPlayer(t *testing.T) {
	if os.Getenv("SPIRE_PACKAGED_TEST") != "1" {
		t.Skip("requires prepared installer assets")
	}
	s, o := testInstaller(t)
	p, err := bundled()
	testOK(t, err)
	s.data = p
	s.inspect = validateProfile
	s.report = func(percent int, text string) { t.Log(percent, text) }
	installTest(t, s, o)
	putTest(t, filepath.Join(s.root, "User/saves/slot/test.sav"), "retained")
	o.Preset = "lite"
	src := filepath.Join(filepath.Dir(s.root), "test characters")
	// Original 1x1 BGR TGA for the integration test.
	b := make([]byte, 21)
	b[2] = 2
	b[12] = 1
	b[14] = 1
	b[16] = 24
	putTest(t, filepath.Join(src, "pmha01.tga"), string(b))
	o.Inputs = map[string]string{"redrob": src}
	changed := installTest(t, s, o)
	if !changed.Models || changed.layers()[0] != "spire-light-lite" {
		t.Fatal("missing updated content")
	}
	if err := validateProfile(s.root, changed); err != nil {
		t.Fatal(err)
	}
	state, err := loadSession(s.root, changed)
	testOK(t, err)
	state.p.Preset = "high"
	state.p.Haze = false
	state.settings["game.combat_mode"] = classic
	dir := filepath.Join(filepath.Dir(s.root), "test mod")
	putTest(t, filepath.Join(dir, "mod.toml"), `[mod]
id="demo-addon"
name="Demo Addon"
version="1.0.0"
game="k1"
engine_api="0.4"
tier=1
[capabilities]
assets=true
`)
	putTest(t, filepath.Join(dir, "Override/demo.tga"), string(b))
	_, err = mods.Import(s.root, dir)
	testOK(t, err)
	ctx := context.Background()
	testOK(t, state.prepare(ctx))
	list, err := state.command(ctx, "mod", "list", "--game", "k1", "--json").Output()
	testOK(t, err)
	t.Logf("Session: %s", list)
	for _, want := range []string{"demo-addon", "spire-light-full", "spire-light-characters", "spire-session"} {
		if !strings.Contains(string(list), want) {
			t.Fatal("missing", want)
		}
	}
	if strings.Contains(string(list), "spire-light-dantooine-haze") {
		t.Fatal("disabled layer loaded")
	}
	// Verify the benchmark entry point in the actual player build without
	// trying to render a scene from mock game data.
	help, err := state.command(ctx, "play", "--help").CombinedOutput()
	testOK(t, err)
	for _, flag := range []string{"--stage", "--headless", "--cmds", "--size"} {
		if !strings.Contains(string(help), flag) {
			t.Fatalf("missing KJK play option %s: %.220s", flag, help)
		}
	}
	_, err = lighting.Status(ctx, state.command)
	testOK(t, err)
	folder := filepath.Join(filepath.Dir(s.root), "JA")
	putTest(t, filepath.Join(folder, "GameData/base/assets0.pk3"), "")
	putTest(t, filepath.Join(folder, "GameData/base/ext_data/sabers/fake"), "")
	_, err = state.academy(ctx, folder)
	testOK(t, err)
	if _, err = state.academy(ctx, o.K1); err == nil {
		t.Fatal("KOTOR was accepted as JA")
	}
	state.p.AutoInstall = true
	state.settings["display.lighting"] = "baked"
	testOK(t, state.store(""))
	changed.Version = "1.1.0"
	testOK(t, writeRecord(s.root, changed))
	testOK(t, s.upgrade(changed))
	updated, err := readRecord(s.root)
	testOK(t, err)
	next, err := loadSession(s.root, updated)
	testOK(t, err)
	if updated.Version != version || !next.p.AutoInstall || !updated.Models || next.p.Haze || next.settings["display.lighting"] != "baked" {
		t.Fatal("upgrade failed to retain state")
	}
	testOK(t, next.prepare(ctx))
	testOK(t, s.uninstall())
	if readTest(t, filepath.Join(s.root, "User/saves/slot/test.sav")) != "retained" {
		t.Fatal("save changed")
	}
}
