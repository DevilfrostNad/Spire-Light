package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// KJK owns key names and modifier handling. Only show simple function keys
// here. For a chord, an unbound action or older players, keep the menu path.
func (s session) combatHint() string {
	const menu = "Esc → Gameplay → Combat Mode"
	if s.tapSupport && s.settings["install.ja"] != "" {
		key, ok := s.settings["key.switch_combat_mode"]
		if !ok {
			key = "F7"
		}
		switch key {
		case "F1", "F2", "F3", "F4", "F5", "F6", "F7", "F8", "F9", "F10", "F11", "F12":
			return "Смена режима боя во время игры — " + key + " или " + menu + "."
		}
	}
	return "Для смены боя открой " + menu + " и нажми стрелку."
}

// KJK's own Combat Mode selector writes both keys for a real-time mode.
// Picking just a folder must not switch modes or change the player's rules.
func (s *session) selectAcademy(path string, enable bool) {
	s.settings["install.ja"] = path
	if enable {
		s.settings["game.combat_mode"] = "ja"
		s.settings["game.saber_rules"] = "ja"
	}
}

// Prefer the player's installation. Only automatic discovery may recover
// from a moved installation. An explicit folder pick is checked on its own.
func (s session) findAcademy(ctx context.Context) (string, error) {
	return locateAcademy(ctx, s.settings["install.ja"], s.academy)
}

func locateAcademy(ctx context.Context, saved string, probe func(context.Context, string) (string, error)) (string, error) {
	if saved != "" {
		if path, err := probe(ctx, saved); err == nil {
			return path, nil
		}
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return probe(ctx, "")
}

func (s session) academyCommand(ctx context.Context, folder string) *exec.Cmd {
	args := []string{"installs", "--json"}
	if folder != "" {
		args = append(args, "--check", "ja", folder)
	}
	cmd := s.effective().command(ctx, s.root, args...)
	if folder == "" && s.settings["install.ja"] != "" {
		// Without an override, KJK would re-read the stale install.ja from
		// settings.json. An empty value takes precedence over that file, then
		// vfs::discover treats the empty variable as a request to search Steam/GOG.
		cmd.Env = append(cmd.Env, "KJK_JA=")
	}
	return cmd
}

func (s session) academy(ctx context.Context, folder string) (string, error) {
	if folder != "" && !filepath.IsAbs(folder) {
		return "", errors.New("Укажите полный путь к Jedi Academy или GameData.")
	}
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	data, err := playerOutput(s.academyCommand(ctx, folder))
	if err != nil {
		if ctx.Err() != nil {
			return "", fmt.Errorf("Проверка Jedi Academy прервана. %w", ctx.Err())
		}
		return "", fmt.Errorf("Не удалось проверить Jedi Academy. %w", err)
	}
	return academyResult(data, folder)
}

// 'installs --check' exits successfully even for refused folders. Only the
// ja row's status tells us whether KJK can use this particular installation.
func academyResult(data []byte, folder string) (string, error) {
	var report struct {
		Games []struct{ Game, Status, Path, Why string }
	}
	if err := json.Unmarshal(data, &report); err != nil {
		return "", errors.New("Не удалось прочитать ответ KJK о Jedi Academy.")
	}
	for _, g := range report.Games {
		if g.Game != "ja" {
			continue
		}
		if g.Status == "found" && filepath.IsAbs(g.Path) && (folder == "" || filepath.Clean(g.Path) == filepath.Clean(folder)) {
			return g.Path, nil
		}
		if g.Status == "refused" {
			switch {
			case strings.Contains(g.Why, "Jedi Outcast"):
				return "", errors.New("В этой папке Jedi Outcast. Выберите папку Jedi Academy или её GameData.")
			case strings.Contains(g.Why, "no lightsabers"):
				return "", errors.New("KJK не нашёл данные световых мечей. Нужна полная установка Jedi Academy.")
			case folder != "":
				return "", errors.New("KJK не распознал Jedi Academy. Выберите папку игры или GameData с base/assets0.pk3.")
			}
		}
	}
	return "", errors.New("Jedi Academy не найдена. Выберите папку игры или вернитесь к классическому бою.")
}
