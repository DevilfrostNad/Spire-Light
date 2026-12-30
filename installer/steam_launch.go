package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"spirelight/steamcheck"
)

const steamFlag = "--steam-k1"

// Steam expands %command% to the original game's command line. The user
// pastes this into KOTOR I's properties. Nothing edits the Steam library.
func steamLaunchOptions(root string) (string, error) {
	if !filepath.IsAbs(root) || strings.ContainsAny(root, "\"\r\n\x00") || strings.Contains(strings.ToLower(root), "%command%") {
		return "", fmt.Errorf("Путь к Spire Light нельзя использовать в параметрах Steam.")
	}
	return `"` + filepath.Join(root, launcherPath) + `" ` + steamFlag + ` %command%`, nil
}

// Validate against the original installation even if the chosen profile
// uses a translated copy or K1R. Never run or forward the supplied command.
func checkSteamK1(base string, command []string, appID, gameID string) error {
	want := strconv.Itoa(steamcheck.K1)
	if (appID != "" && appID != want) || (gameID != "" && gameID != want) {
		return fmt.Errorf("Эта команда предназначена только для KOTOR I в Steam (32370). Проверьте параметры запуска игры.")
	}
	if len(command) != 1 || !filepath.IsAbs(command[0]) || !strings.EqualFold(filepath.Base(command[0]), "swkotor.exe") {
		return fmt.Errorf("Откройте «Время в Steam» в Spire Light и заново скопируйте всю команду, включая %%command%%, в параметры запуска KOTOR I.")
	}
	base = filepath.Clean(base)
	if name := filepath.Base(base); strings.EqualFold(name, "SteamAssets") || strings.EqualFold(name, "GameData") {
		base = filepath.Dir(base)
	}
	expected, err := os.Stat(filepath.Join(base, "swkotor.exe"))
	if err != nil || !expected.Mode().IsRegular() {
		return fmt.Errorf("В папке исходной KOTOR I нет swkotor.exe. Проверьте путь к игре в установщике Spire Light.")
	}
	if !strings.EqualFold(filepath.Clean(command[0]), filepath.Join(base, "swkotor.exe")) {
		return fmt.Errorf("Steam запускает другую копию KOTOR I. Укажите её папку в установщике Spire Light.")
	}
	return nil
}
