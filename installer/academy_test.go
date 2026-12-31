package main

import (
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestCombatHint(t *testing.T) {
	s := session{settings: map[string]string{"install.ja": "ja"}}
	menu := s.combatHint()
	if strings.Contains(menu, "F7") || !strings.Contains(menu, "Esc → Gameplay → Combat Mode") {
		t.Fatal(menu)
	}
	s.tapSupport = true
	if !strings.Contains(s.combatHint(), "F7") {
		t.Fatal("missing default")
	}
	for _, key := range []string{"F6", "F12"} {
		s.settings["key.switch_combat_mode"] = key
		if hint := s.combatHint(); !strings.Contains(hint, key) || strings.Contains(hint, "F7") || !strings.Contains(hint, "Combat Mode") {
			t.Fatal(hint)
		}
	}
	for _, key := range []string{"none", "", "Shift+F7", "MouseLeft", "F7\nother"} {
		s.settings["key.switch_combat_mode"] = key
		if hint := s.combatHint(); hint != menu {
			t.Fatal(hint)
		}
	}
	delete(s.settings, "key.switch_combat_mode")
	delete(s.settings, "install.ja")
	if s.combatHint() != menu {
		t.Fatal("missing Academy")
	}
}

func TestAcademySelection(t *testing.T) {
	setup, o := testInstaller(t)
	record := installTest(t, setup, o)
	s, err := loadSession(setup.root, record)
	testOK(t, err)
	folder := filepath.Join(filepath.Dir(setup.root), "Jedi Academy")
	s.settings["game.saber_rules"] = "advanced"
	s.selectAcademy(folder, false)
	if s.settings["install.ja"] != folder || s.settings["game.combat_mode"] != classic || s.settings["game.saber_rules"] != "advanced" {
		t.Fatal(s.settings)
	}
	s.selectAcademy(folder, true)
	testOK(t, s.store(""))
	loaded, err := loadSession(setup.root, record)
	testOK(t, err)
	if loaded.settings["install.ja"] != folder || loaded.settings["game.combat_mode"] != "ja" || loaded.settings["game.saber_rules"] != "ja" {
		t.Fatal(loaded.settings)
	}
}

func TestAcademySearchOrder(t *testing.T) {
	for _, tc := range []struct {
		name, saved, valid, want string
		calls                    []string
	}{
		{"new", "", "auto", "auto", []string{""}},
		{"chosen", "old", "old", "old", []string{"old"}},
		{"moved", "old", "auto", "auto", []string{"old", ""}},
		{"removed", "old", "", "", []string{"old", ""}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls []string
			path, err := locateAcademy(context.Background(), tc.saved, func(ctx context.Context, dir string) (string, error) {
				calls = append(calls, dir)
				if dir == "" {
					dir = "auto"
				}
				if dir == tc.valid {
					return dir, nil
				}
				return "", errors.New("missing")
			})
			if !slices.Equal(calls, tc.calls) || path != tc.want || (err == nil) != (tc.want != "") {
				t.Fatal(calls, path, err)
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, err := locateAcademy(ctx, "stale", func(ctx context.Context, dir string) (string, error) {
		if dir == "" {
			t.Fatal("retried after cancellation")
		}
		cancel()
		return "", ctx.Err()
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestAcademyCleanSearch(t *testing.T) {
	root := t.TempDir()
	const stale = "obsolete"
	t.Setenv("KJK_JA", "parent")
	s := session{root: root, settings: map[string]string{"install.ja": stale}}
	ctx := context.Background()
	env := func(cmd *exec.Cmd) []string {
		var vars []string
		for _, v := range cmd.Environ() {
			if strings.HasPrefix(strings.ToUpper(v), "KJK_JA=") {
				vars = append(vars, v)
			}
		}
		return vars
	}
	probe := s.academyCommand(ctx, "")
	if !slices.Equal(probe.Args[1:], []string{"installs", "--json"}) || !slices.Equal(env(probe), []string{"KJK_JA="}) {
		t.Fatal(probe.Args, env(probe))
	}
	pick := filepath.Join(root, "Игра JA", "GameData")
	cmd := s.academyCommand(ctx, pick)
	if !slices.Equal(cmd.Args[1:], []string{"installs", "--json", "--check", "ja", pick}) || len(env(cmd)) != 0 {
		t.Fatal(cmd.Args, env(cmd))
	}
	if s.settings["install.ja"] != stale {
		t.Fatal("changing the lookup modified settings")
	}
	if _, err := s.academy(ctx, "relative"); err == nil {
		t.Fatal("accepted relative path")
	}
	s.selectAcademy(pick, false)
	if !slices.Equal(env(s.command(ctx, "--game", "k1")), []string{"KJK_JA=" + pick}) {
		t.Fatal("game did not receive selected path")
	}
}

func TestAcademyReport(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Jedi Academy")
	row := map[string]string{"game": "ja", "status": "found", "path": path}
	report := func() []byte {
		b, err := json.Marshal(map[string]any{"games": []map[string]string{{"game": "k1", "status": "found", "path": path}, row}})
		testOK(t, err)
		return b
	}
	for _, folder := range []string{"", path} {
		got, err := academyResult(report(), folder)
		testOK(t, err)
		if got != path {
			t.Fatal(got)
		}
	}
	if _, err := academyResult(report(), filepath.Dir(path)); err == nil {
		t.Fatal("accepted unrelated selection")
	}
	for _, why := range []string{"This folder contains Star Wars Jedi Knight II: Jedi Outcast.", "The Jedi Academy files in this folder have no lightsabers.", "not a Jedi Academy install: base/ has no assets0.pk3"} {
		row["status"] = "refused"
		row["why"] = why
		if _, err := academyResult(report(), path); err == nil {
			t.Fatal(why)
		}
	}
	for _, bad := range []string{"invalid", "{}", `{"games":[{"game":"ja","status":"missing"}]}`, `{"games":[{"game":"ja","status":"found","path":"relative"}]}`} {
		if _, err := academyResult([]byte(bad), ""); err == nil {
			t.Fatal(bad)
		}
	}
}
