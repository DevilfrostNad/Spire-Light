package main

import (
	"context"

	"spirelight/desktop"
	"spirelight/mods"
)

func (h *hub) nexusPage() {
	h.head(nexus, "Nexus Mods", "Откройте «Файлы» у автора и скачайте один вариант для KOTOR I.")
	for i, m := range mods.NexusCatalog() {
		y := 145 + 48*i
		h.txt(nexus, "", m.Name, 264, y, 374, 23, 16, snow, true)
		h.txt(nexus, "", m.Hint+"   ·   "+m.Author, 264, y+22, 370, 20, 14, soft, false)
		h.btn(nexus, "", "Файлы  ↗", 642, y+2, 116, 37, "accent", func() {
			browse(h.hwnd, m.URL()+"?tab=files")
		})
		h.btn(nexus, "", "ZIP", 768, y+2, 68, 37, "small", func() {
			if file := desktop.Zip(h.hwnd, m.Name); file != "" {
				h.importNexus(file, m)
			}
		})
		h.btn(nexus, "", "Папка", 846, y+2, 104, 37, "small", func() {
			if dir := desktop.Folder(h.hwnd, m.Name); dir != "" {
				h.importNexus(dir, m)
			}
		})
	}
	h.btn(nexus, "", "К каталогу", 264, 496, 158, 42, "", func() { h.show(catalog) })
	h.txt(nexus, "", "Для планет лучше TPC. Распакуйте 7z и RAR заранее.", 445, 496, 505, 21, 15, ice, false)
	h.txt(nexus, "", "Совместимость в игре ещё проверяется.", 445, 518, 505, 21, 14, soft, false)
}

func (h *hub) importNexus(source string, m mods.NexusMod) {
	h.work("Проверяем "+m.Name+"…", true, func(ctx context.Context, s session, report func(int, string)) (func(), error) {
		item, err := mods.ImportNexus(ctx, s.root, source, m.Number, report)
		return func() {
			h.show(addons)
			for i, row := range h.items {
				if row.ID == item.ID {
					h.cursor = i
					break
				}
			}
			h.refreshMods()
			h.message("Подключён мод " + item.Name)
		}, err
	})
}
