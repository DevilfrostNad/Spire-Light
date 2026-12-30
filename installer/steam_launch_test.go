package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSteamOptions(t *testing.T) {
	root := filepath.Join(t.TempDir(), "Игры & моды (x64)", "SpireLight")
	line, err := steamLaunchOptions(root)
	testOK(t, err)
	want := `"` + filepath.Join(root, "App", "Spire Light.exe") + `" --steam-k1 %command%`
	if line != want || strings.Count(line, "%command%") != 1 {
		t.Fatalf("got %q, want %q", line, want)
	}
	for _, bad := range []string{"", "relative/path", root + "\"", root + "\n", root + "\x00", root + "%COMMAND%"} {
		if line, err := steamLaunchOptions(bad); err == nil || line != "" {
			t.Errorf("bad root generated %q", line)
		}
	}
}

func TestSteamOnlyUsesTheOriginalK1(t *testing.T) {
	root := t.TempDir()
	k1 := filepath.Join(root, "steamapps", "common", "Игра KOTOR I")
	game := filepath.Join(k1, "swkotor.exe")
	putTest(t, game, "untouched")
	other := filepath.Join(root, "другая копия", "swkotor.exe")
	putTest(t, other, "another game")
	before := snapshotTest(t, root)
	defer unchangedTest(t, root, before)

	for _, base := range []string{k1, filepath.Join(k1, "SteamAssets"), filepath.Join(k1, "GameData")} {
		for _, id := range [][2]string{{"32370", "32370"}, {"", ""}, {"32370", ""}, {"", "32370"}} {
			if err := checkSteamK1(base, []string{game}, id[0], id[1]); err != nil {
				t.Errorf("base %q, ids %v: %v", base, id, err)
			}
		}
	}
	for _, tc := range []struct {
		name        string
		args        []string
		app, gameID string
	}{
		{"wrong app", []string{game}, "208580", ""},
		{"conflicting app", []string{game}, "32370", "208580"},
		{"invalid app", []string{game}, "32370x", ""},
		{"missing placeholder", nil, "32370", ""},
		{"unexpanded placeholder", []string{"%command%"}, "32370", ""},
		{"relative", []string{"swkotor.exe"}, "32370", ""},
		{"second game", []string{filepath.Join(k1, "swkotor2.exe")}, "32370", ""},
		{"another copy", []string{other}, "32370", ""},
		{"extra flags", []string{game, "--apply-release", "1.0.0", "data"}, "32370", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := checkSteamK1(k1, tc.args, tc.app, tc.gameID); err == nil {
				t.Fatal("wrong invocation accepted")
			}
		})
	}
	missing := filepath.Join(root, "gone")
	if checkSteamK1(missing, []string{filepath.Join(missing, "swkotor.exe")}, "32370", "") == nil {
		t.Fatal("absent game allowed")
	}
}

func TestSteamAndDesktopShareThePlayerCommand(t *testing.T) {
	setup, o := testInstaller(t)
	record := installTest(t, setup, o)
	s, err := loadSession(setup.root, record)
	testOK(t, err)
	t.Setenv("SteamAppId", "32370")
	t.Setenv("KJK_SPIRE_PORTRAITS", "off")
	t.Setenv("KJK_LEGACY_BLEND_MERGE", "1")
	s.setPortraits(true)
	s.p.Detail = modelDetail{People: true, Weapons: true}
	s.p.K1R = true
	s.p.K1RPath = filepath.Join(t.TempDir(), "Отдельная копия K1R")
	if err := checkSteamK1(s.base.K1, []string{filepath.Join(o.K1, "swkotor.exe")}, os.Getenv("SteamAppId"), ""); err != nil {
		t.Fatal(err)
	}
	cmd, err := s.playerCommand()
	testOK(t, err)
	if cmd.Path != filepath.Join(s.root, playerPath) || len(cmd.Args) != 5 || cmd.Args[1] != "--game" || cmd.Args[2] != "k1" || cmd.Args[3] != "--profile" || cmd.Args[4] != filepath.Join(s.root, runPath) {
		t.Fatal(cmd.Args)
	}
	want := map[string]string{
		"SteamAppId": "32370", "KJK_KOTOR1": s.p.K1RPath, "KJK_LEGACY_BLEND_MERGE": "0",
		"KJK_SAVES": filepath.Join(s.root, k1rSaves), "KJK_SPIRE_PORTRAITS": "on",
		"KJK_SPIRE_DETAIL": "people,weapons", "KJK_SPIRE_MODELS": "off",
	}
	for _, pair := range cmd.Environ() {
		k, v, _ := strings.Cut(pair, "=")
		for key, val := range want {
			if strings.EqualFold(k, key) && v == val {
				delete(want, key)
			}
		}
	}
	if len(want) != 0 {
		t.Errorf("missing settings %v", want)
	}
}
