package main

import (
	"path/filepath"
	"strings"

	"spirelight/characters"
	"spirelight/desktop"
)

const (
	upscaleFolder      = "Upscale+ · Папка…"
	upscaleZip         = "Upscale+ · ZIP…"
	upscaleHint        = "Сразу 3 группы. Мантии — в броне. Распакуйте 7z и RAR."
	upscaleFolderWidth = 150
	upscaleZipWidth    = 130
	upscaleHintWidth   = 386
)

// Keep the regular per-row controls and their individual callbacks in both windows.
func (u *ui) upscaleRow(page, x, y int, assign func(string, string)) {
	pick := func(open func(uintptr, string) string) func() {
		return func() {
			path := open(u.hwnd, "Upscale+ · Герой и экипаж, жители планет, броня, оружие и дроиды")
			applyUpscale(u.inputs, path, func(message string) bool {
				return alert(u.hwnd, message, 0x124)
			}, assign)
		}
	}
	u.button(page, upscaleFolder, x, y, upscaleFolderWidth, 32, "small", pick(desktop.Folder))
	x += upscaleFolderWidth + 8
	u.button(page, upscaleZip, x, y, upscaleZipWidth, 32, "small", pick(desktop.Zip))
	x += upscaleZipWidth + 12
	if u.hub != nil {
		u.hub.txt(page, "", upscaleHint, x, y, upscaleHintWidth, 32, 14, soft, false)
	} else {
		u.label(page, upscaleHint, x, y, upscaleHintWidth, 32, 14, dim, false)
	}
}

func applyUpscale(inputs map[string]string, path string, confirm func(string) bool, assign func(string, string)) {
	if path == "" {
		return
	}
	var keys, changes []string
	for _, src := range characters.Sources {
		switch src.Key {
		case "redrob", "citizens", "gear":
			keys = append(keys, src.Key)
			if old := inputs[src.Key]; old != "" && !strings.EqualFold(filepath.Clean(old), filepath.Clean(path)) {
				changes = append(changes, src.Label+" — "+old)
			}
		}
	}
	if len(changes) != 0 && !confirm("Заменить выбранные источники набором Upscale+?\n\n"+
		strings.Join(changes, "\n")+"\n\nНовый источник для трёх групп\n"+path) {
		return
	}
	for _, key := range keys {
		assign(key, path)
	}
}
