package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"spirelight/characters"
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
	ctx := context.Background()

	// Measurements must use the active layers without publishing a profile,
	// even on failure. The temporary file must work with KJK and disappear.
	before := readTest(t, filepath.Join(s.root, configPath))
	name := ""
	err = state.withCheckedProfile(ctx, func(path, body string) error {
		name = path
		if path == filepath.Join(s.root, runPath) || readTest(t, path) != body || strings.Contains(body, "spire-light-dantooine-haze") {
			t.Fatal("incorrect temporary profile")
		}
		return context.Canceled
	})
	if err != context.Canceled || name == "" || readTest(t, filepath.Join(s.root, configPath)) != before {
		t.Fatalf("profile persisted during cancelled test: %v", err)
	}
	missingTest(t, name)

	// Verify a generated speech profile and the four KJK material maps
	// with the production CLI, then restore the setup's character pack.
	in := portraitInputs(t)
	putTest(t, filepath.Join(in["redrob"], "n_traskh.tga"), string(b))
	b[20] = 255 // Skin in an RGB mask. The source texture stays black.
	putTest(t, filepath.Join(in["redrob"], "n_traskh_slp.tga"), string(b))
	b[20] = 0
	state.setPortraits(true)
	testOK(t, state.buildModels(in, characters.Options{FacialAnimation: true}, nil))
	testOK(t, state.prepare(ctx))
	testOK(t, state.verifyModels())
	if p := state.portraitPlan(); !p.head || !p.uniform || !p.mask || p.maps != 5 || p.materials != changed.Enhanced {
		t.Fatal(p)
	}
	result, err := playerOutput(state.command(ctx, "mod", "list", "--game", "k1", "--json"))
	testOK(t, err)
	if !strings.Contains(string(result), "spire-light-characters") {
		t.Fatalf("missing portrait pack %s", result)
	}
	testOK(t, state.changeModels(nil, nil))
	testOK(t, state.prepare(ctx))

	// Run the actual profile checker against a synthetic K1R installation.
	state.p.K1RPath = restorationCopy(t)
	state.p.K1R = true
	testOK(t, state.prepare(ctx))
	if state.settings["install.k1"] != state.p.K1RPath || !strings.Contains(readTest(t, filepath.Join(s.root, runPath)), "name = \"override\"\nenabled = true") {
		t.Fatal("K1R profile missing its patched installation or Override")
	}
	putTest(t, filepath.Join(s.root, k1rSaves, "slot/test.sav"), "isolated")
	testOK(t, os.Remove(filepath.Join(state.p.K1RPath, "Override", "globalcat.2da")))
	if state.prepare(ctx) == nil {
		t.Fatal("partially removed K1R allowed")
	}
	state.p.K1R = false
	testOK(t, state.prepare(ctx))
	if state.settings["install.k1"] != o.K1 {
		t.Fatal("original game path not restored")
	}

	edit := func(slot int, save bool) {
		t.Helper()
		shown, err := mods.ProfileStatus(s.root, slot)
		testOK(t, err)
		testOK(t, mods.EditProfile(ctx, s.root, slot, shown, save))
	}
	edit(1, true)
	// Import a loose Override without a mod.toml, as shipped by a K1 retexture.
	nexus := t.TempDir()
	stars := make([]byte, 18)
	stars[2], stars[12], stars[14], stars[16] = 2, 2, 2, 24
	stars = append(stars, 16, 8, 4, 240, 230, 220, 32, 12, 4, 12, 8, 4)
	putTest(t, filepath.Join(nexus, "Override", "lsp_stars02.tga"), string(stars))
	entry, err := mods.ImportNexus(ctx, s.root, nexus, 41, nil)
	testOK(t, err)
	if entry.ID != "nexus-k1-41" || readTest(t, filepath.Join(s.root, "User", "Addons", entry.ID, "Override", "lsp_stars02.tga")) != string(stars) {
		t.Fatal("Nexus import did not preserve the K1 texture")
	}
	testOK(t, state.prepare(ctx))
	data, err := playerOutput(state.command(ctx, "mod", "list", "--game", "k1", "--json"))
	testOK(t, err)
	var active struct {
		OK            bool
		Game, Profile string
		Mods          []struct {
			Name, Paused string
			Enabled      bool
		}
	}
	testOK(t, json.Unmarshal(data, &active))
	loaded := false
	for _, row := range active.Mods {
		if row.Name == entry.ID && row.Enabled && row.Paused == "" {
			loaded = true
		}
	}
	if !active.OK || active.Game != "k1" || active.Profile != "spire-session" || !loaded {
		t.Fatalf("KJK did not enable the imported Nexus layer: %s", data)
	}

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
	edit(2, true)
	testOK(t, mods.Move(s.root, entry.ID, 1))
	edit(3, true)
	for _, tc := range []struct {
		slot int
		want []string
	}{
		{2, []string{entry.ID, "demo-addon"}},
		{1, nil},
		{3, []string{"demo-addon", entry.ID}},
	} {
		edit(tc.slot, false)
		testOK(t, state.prepare(ctx))
		result, err := playerOutput(state.command(ctx, "mod", "list", "--game", "k1", "--json"))
		testOK(t, err)
		active.Mods = nil
		testOK(t, json.Unmarshal(result, &active))
		var order []string
		full := false
		for _, layer := range active.Mods {
			if !layer.Enabled || layer.Paused != "" {
				continue
			}
			switch layer.Name {
			case "demo-addon", entry.ID:
				order = append(order, layer.Name)
			case "spire-light-full":
				full = true
			case "spire-light-dantooine-haze":
				t.Fatal("profile enabled the disabled Haze layer")
			}
		}
		if !active.OK || active.Game != "k1" || active.Profile != "spire-session" || !full || !slices.Equal(order, tc.want) {
			t.Fatalf("profile %d: unexpected player layers %s", tc.slot, result)
		}
	}
	testOK(t, mods.Remove(s.root, entry.ID))
	testOK(t, state.prepare(ctx))
	list, err := playerOutput(state.command(ctx, "mod", "list", "--game", "k1", "--json"))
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
	if strings.Contains(string(list), entry.ID) {
		t.Fatal("removed Nexus layer still present")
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
	state.afterPlayer()
	testOK(t, err)
	folder := filepath.Join(filepath.Dir(s.root), "JA")
	putTest(t, filepath.Join(folder, "GameData/base/assets0.pk3"), "")
	putTest(t, filepath.Join(folder, "GameData/base/ext_data/sabers/fake"), "")
	// A stale path must not override a newly picked, valid installation.
	state.settings["install.ja"] = filepath.Join(folder, "removed")
	for _, pick := range []string{folder, filepath.Join(folder, "GameData")} {
		path, err := state.academy(ctx, pick)
		testOK(t, err)
		if path != pick {
			t.Fatalf("checked %q but returned %q", pick, path)
		}
	}
	state.selectAcademy(folder, true)
	if _, err = state.academy(ctx, o.K1); err == nil {
		t.Fatal("KOTOR was accepted as JA")
	}
	state.settings["game.combat_mode"] = "advanced"
	testOK(t, state.prepare(ctx))
	saved, err := loadSession(s.root, changed)
	testOK(t, err)
	if saved.settings["game.combat_mode"] != "advanced" || saved.settings["game.saber_rules"] != "advanced" || saved.settings["install.ja"] != folder {
		t.Fatalf("changed real-time choice: %v", saved.settings)
	}
	state.settings["game.combat_mode"] = classic
	delete(state.settings, "install.ja")
	state.p.AutoInstall = true
	// A profile check and a settings write use the same player path.
	// Repeat with no delay so a transient Windows lock cannot be hidden
	// behind the time needed to open the next page.
	state.p.Motion.Feet = "collision"
	state.p.Motion.FreezeSway = true
	state.p.LightmapGuard = true
	state.p.RoomGuard = true
	state.p.MetalFill = true
	state.p.FaceFill = true
	state.p.WaterGuard = true
	state.p.Edges.Contact = true
	for range 4 {
		testOK(t, state.prepare(ctx))
		testOK(t, state.ready())
	}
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
	if next.p.Motion != state.p.Motion || !next.p.LightmapGuard || !next.p.RoomGuard || !next.p.MetalFill || !next.p.FaceFill || !next.p.WaterGuard || next.p.Edges != state.p.Edges || next.edgeSupport != state.edgeSupport {
		t.Fatal("upgrade changed movement or lighting preferences")
	}
	testOK(t, next.prepare(ctx))
	testOK(t, s.uninstall())
	if readTest(t, filepath.Join(s.root, k1rSaves, "slot/test.sav")) != "isolated" {
		t.Fatal("K1R saves lost")
	}
	if readTest(t, filepath.Join(s.root, "User/saves/slot/test.sav")) != "retained" {
		t.Fatal("save changed")
	}
}
