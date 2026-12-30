package main

import (
	"fmt"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var shotName = regexp.MustCompile(`^(?:kjk|spire)-([0-9]{8}-[0-9]{6})(?:-([1-9][0-9]{0,8}))?\.png$`)

func photoHint(key string) string {
	switch key {
	case "", "F2":
		return "F2 открывает фоторежим в игре или в разговоре. Для выхода нажмите Esc."
	case "none":
		return "Назначьте клавишу Photo mode в настройках управления KJK. Выход — Esc."
	}
	if len(key) > 24 || strings.ContainsAny(key, "\r\n\t\x00&") {
		return "Клавиша входа указана в настройках управления KJK. Выход — Esc."
	}
	return "Клавиша фоторежима в настройках KJK — " + key + ". Для выхода нажмите Esc."
}

func shutterHint(key string, lens bool) string {
	if lens {
		return "Enter или левая кнопка мыши сохраняет кадр без подсказок."
	}
	if key == "" {
		key = "PrintScreen"
	}
	if key == "none" || len(key) > 24 || strings.ContainsAny(key, "\r\n\t\x00&") {
		return "Для снимка нажмите левую кнопку мыши, пока камера захватывает курсор."
	}
	return "Снимок без подсказок — " + key + " или левая кнопка мыши."
}

// KJK names shots by UTC second and uses numeric suffixes starting at 2.
// Compare those suffixes numerically and never follow a link out of User.
func photoTarget(root string, latest bool) (string, error) {
	const sub = "User/screenshots"
	if err := realDir(root); err != nil {
		return "", err
	}
	if err := plain(root, sub); err != nil {
		return "", err
	}
	dir := filepath.Join(root, sub)
	if err := realDir(dir); err != nil {
		return "", err
	}
	if !latest {
		return dir, nil
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	var last, stamp string
	var serial int
	for _, file := range files {
		m := shotName.FindStringSubmatch(file.Name())
		if m == nil || file.IsDir() {
			continue
		}
		n := 1
		if m[2] != "" {
			n, _ = strconv.Atoi(m[2])
			if n < 2 {
				continue
			}
		}
		if m[1] < stamp || m[1] == stamp && n <= serial {
			continue
		}
		info, err := file.Info()
		if err != nil || !info.Mode().IsRegular() || reparse(info) {
			continue
		}
		last, stamp, serial = file.Name(), m[1], n
	}
	if last == "" {
		return "", os.ErrNotExist
	}
	target := filepath.Join(dir, last)
	if err := plain(root, sub+"/"+last); err != nil {
		return "", err
	}
	file, err := os.Open(target)
	if err != nil {
		return "", err
	}
	defer file.Close()
	if _, err := png.DecodeConfig(io.LimitReader(file, 1<<20)); err != nil {
		return "", fmt.Errorf("Не удалось прочитать заголовок PNG. Откройте папку снимков.")
	}
	return target, nil
}
