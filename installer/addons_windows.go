package main

import (
	"context"
	"fmt"
	"maps"
	"path/filepath"

	"spirelight/characters"
	"spirelight/desktop"
	"spirelight/mods"
)

func (h *hub) modPages() {
	h.head(addons, "Моды", "Настройки встроенных пакетов и порядок дополнительных модов KJK для первой части.")
	h.pair(addons, "ship", "Эндар Спайр", 264, 153, 328, func() { h.change(func(s *session) { s.p.Ship = !s.p.Ship }) })
	h.pair(addons, "haze", "Дымка Дантуина", 622, 153, 328, func() { h.change(func(s *session) { s.p.Haze = !s.p.Haze }) })
	h.pair(addons, "chars", "Модели сообщества", 264, 207, 328, func() {
		if !h.s.p.LocalModels && !h.s.base.Models {
			h.show(models)
			return
		}
		h.change(func(s *session) { s.p.Characters = !s.p.Characters })
	})
	h.btn(addons, "", "Выбрать модели…", 622, 207, 185, 40, "accent", func() { h.show(models) })
	h.btn(addons, "", "До и после", 819, 207, 131, 40, "", func() { h.show(portraits) })
	h.btn(addons, "stockSet", "Материалы K1…", 264, 272, 166, 40, "accent", h.offerStockSet)
	h.btn(addons, "", "Каталог модов", 439, 272, 157, 40, "accent", func() { h.show(catalog) })
	h.btn(addons, "", "Nexus Mods", 605, 272, 120, 40, "accent", func() { h.show(nexus) })
	h.btn(addons, "", "Из папки…", 734, 272, 111, 40, "", func() {
		if dir := desktop.Folder(h.hwnd, "Мод KJK, Protocol Droid HD, Hi-Res Beam, Brunette PFHC01, интерьер Quanon или NormalMaps"); dir != "" {
			h.importMod(dir)
		}
	})
	h.btn(addons, "", "Из ZIP…", 854, 272, 96, 40, "", func() {
		if file := desktop.Zip(h.hwnd, "Мод KJK или High Quality Cockpit Skyboxes 1.0"); file != "" {
			h.importMod(file)
		}
	})
	h.btn(addons, "prev", "‹", 264, 336, 51, 47, "", func() { h.selectMod(-1) })
	h.txt(addons, "modName", "", 331, 336, 554, 47, 17, snow, true)
	h.btn(addons, "next", "›", 899, 336, 51, 47, "", func() { h.selectMod(1) })
	for j, key := range []string{"enable", "earlier", "later", "remove"} {
		h.btn(addons, key, []string{"Включить", "Раньше", "Позже", "Удалить"}[j], 264+j*175, 409, 161, 42, choose(j == 3, "warn", ""), func() { h.editMod(key) })
	}
	h.btn(addons, "k1rOpen", "Сюжет  ·  K1R", 264, 482, 133, 46, "accent", func() { h.show(restoration) })
	h.btn(addons, "", "Профили модов", 407, 482, 164, 46, "", func() { h.show(modProfiles) })
	h.btn(addons, "", "Окружение", 581, 482, 138, 46, "", func() { h.show(environments) })
	h.modProfilePage()
	h.btn(addons, "checkOverlaps", "Проверить конфликты", 729, 482, 221, 46, "", func() {
		h.work("Сверяем файлы и ячейки 2DA…", true, func(ctx context.Context, s session, _ func(int, string)) (func(), error) {
			report, err := s.overlapReport(ctx)
			return func() {
				h.message("Проверка пакетов завершена")
				alert(h.hwnd, report, 0x40)
			}, err
		})
	})
	h.head(models, "Модели сообщества", "Распакуйте 7z и RAR. Папку можно указать повторно. Мантии — в строке брони.")
	for j, src := range characters.Sources {
		y := 148 + 37*j
		h.txt(models, "", src.Label, 264, y, 199, 33, 15, snow, true)
		if src.URL == "" {
			h.txt(models, "", src.Author, 478, y, 131, 33, 15, soft, false)
		} else {
			h.btn(models, "", src.Author+" ↗", 465, y, 144, 33, "small", func() { browse(h.hwnd, src.URL) })
		}
		h.txt(models, "file"+src.Key, "—", 623, y, 120, 33, 14, soft, false)
		h.btn(models, "", "Папка", 750, y, 82, 33, "small", func() {
			if p := desktop.Folder(h.hwnd, src.Label); p != "" {
				h.selectInput(src.Key, p)
			}
		})
		h.btn(models, "", "ZIP", 840, y, 57, 33, "small", func() {
			if p := desktop.Zip(h.hwnd, src.Label); p != "" {
				h.selectInput(src.Key, p)
			}
		})
		h.btn(models, "", "×", 905, y, 45, 33, "", func() { h.selectInput(src.Key, "") })
	}
	h.btn(models, "modelSpeech", "", 264, 444, 158, 36, "", func() {
		h.modelSpeech = !h.modelSpeech
		h.refresh()
	})
	h.btn(models, "modelLids", "", 432, 444, 148, 36, "", func() {
		h.modelLids = !h.modelLids
		h.refresh()
	})
	h.txt(models, "", "При сборке   ·   Траск, Карт и Бастила", 592, 444, 358, 36, 15, soft, false)
	h.btn(models, "", "Назад", 264, 490, 89, 42, "", func() { h.show(addons) })
	h.btn(models, "", "Редактор масок", 363, 490, 161, 42, "", h.openMaskEditor)
	h.btn(models, "resetModels", "Удалить свой набор", 534, 490, 190, 42, "warn", func() { h.assemble(true) })
	h.btn(models, "", "Собрать и включить", 734, 490, 216, 42, "accent", func() { h.assemble(false) })
}
func (h *hub) selectInput(key, path string) {
	if path == "" {
		delete(h.inputs, key)
		h.put("file"+key, "—")
	} else {
		h.inputs[key] = path
		h.put("file"+key, filepath.Base(path))
	}
}
func (h *hub) assemble(reset bool) {
	inputs := maps.Clone(h.inputs)
	if reset {
		if !h.s.p.LocalModels || !alert(h.hwnd, "Удалить собранный в лаунчере набор? Исходные архивы и модели из установщика останутся.", 0x124) {
			return
		}
		inputs = nil
	} else if len(inputs) == 0 {
		h.message("Выберите ZIP или папку хотя бы в одной строке")
		return
	} else if h.s.p.LocalModels && !alert(h.hwnd, "Заменить текущий набор всеми выбранными источниками?", 0x124) {
		return
	}
	opts := characters.Options{Speech: h.modelSpeech, Eyelids: h.modelLids}
	h.work("Проверяем модели…", false, func(ctx context.Context, s session, report func(int, string)) (func(), error) {
		before := s.p.Detail
		err := s.buildModels(inputs, opts, func(t string) { report(50, t) })
		return func() {
			h.s.p = s.p
			for k := range h.inputs {
				h.selectInput(k, "")
			}
			h.modelSpeech, h.modelLids = false, false
			h.show(addons)
			h.message(modelResult(reset, opts.Speech || opts.Eyelids, s.p.ModelFiles))
			if before != s.p.Detail {
				alert(h.hwnd, "Для групп с новыми моделями детализация выключена, чтобы сглаживание не применялось повторно. Вернуть её можно в разделе «Графика → Детализация моделей».", 0x40)
			}
		}, err
	})
}
func (h *hub) selectMod(delta int) {
	n := len(h.items)
	if n > 0 {
		h.cursor = (h.cursor + delta + n) % n
		h.refreshMods()
	}
}
func (h *hub) refreshMods() {
	if !h.demo && (h.page == addons || h.page == catalog || h.page == environments || h.page == portraits || h.page == uniforms) {
		rows, err := mods.List(h.root)
		if err != nil {
			h.message(err.Error())
		}
		h.items = rows
	}
	h.put("blasterRifle", choose(h.packIndex(mods.BlasterRifleID) >= 0, "К отделке винтовки", "Добавить насечки"))
	h.put("bastilaSuit", choose(h.packIndex(mods.BastilaSuitID) >= 0, "К костюму Бастилы", "Добавить рельеф"))
	h.put("warDroid", choose(h.packIndex(mods.WarDroidID) >= 0, "К покрытию дроида", "Добавить покрытие"))
	h.put("sithPlate", choose(h.packIndex(mods.SithPlateID) >= 0, "К броне ситхов", "Добавить броню"))
	h.put("republicTrim", choose(h.packIndex(mods.RepublicTrimID) >= 0, "К отделке формы", "Добавить отделку"))
	for _, m := range playerMaterials {
		h.put(m.key, choose(h.packIndex(m.id) >= 0, "К материалу "+m.name, "Добавить "+m.name))
	}
	h.put("traskHair", choose(h.packIndex(mods.TraskHairID) >= 0, "К маске Траска", "Добавить маску Траска"))
	carthHair := "Добавить волосы Карта"
	if i := h.packIndex(carthHairMaterial.id); i >= 0 {
		carthHair = choose(h.items[i].Version == "0.1.0", "К маске Карта", "К волосам Карта")
	}
	h.put(carthHairMaterial.key, carthHair)
	h.put("containerPack", choose(h.packIndex(mods.ContainerID) >= 0, "К пакету звуков", "Добавить звуки K1"))
	h.put("valleyHaze", choose(h.packIndex(mods.ValleyID) >= 0, "К пакету Коррибана", "Добавить Коррибан"))
	h.put("duneHaze", choose(h.packIndex(mods.DunesID) >= 0, "К пакету Татуина", "Добавить Татуин"))
	h.put("walkwayLight", choose(h.packIndex(mods.WalkwayID) >= 0, "К свету на помосте", "Добавить помост"))
	h.put("forgeConsole", choose(h.packIndex(mods.ForgeID) >= 0, "К консоли Кузницы", "Добавить Кузницу"))
	h.put("hawkPanels", choose(h.packIndex(mods.HawkID) >= 0, "К приборам", "Добавить приборы"))
	h.put("shadeLight", choose(h.packIndex(mods.ShadeID) >= 0, "К свету в лесу", "Добавить лес"))
	h.put("passagePack", choose(h.packIndex(mods.PassageID) >= 0, "К свету у лифта", "Добавить свет"))
	allowed := func(k string, ok bool) {
		var x uintptr
		if ok {
			x = 1
		}
		enableWin.Call(h.fields[k], x)
	}
	allowed("resetModels", h.s.p.LocalModels)
	n := len(h.items)
	h.cursor = max(0, min(h.cursor, n-1))
	allowed("enable", n > 0)
	allowed("remove", n > 0)
	allowed("earlier", h.cursor > 0)
	allowed("later", h.cursor < n-1)
	allowed("prev", n > 1)
	allowed("next", n > 1)
	if n == 0 {
		h.put("modName", "Внешние пакеты ещё не добавлены")
		return
	}
	m := h.items[h.cursor]
	h.put("modName", fmt.Sprintf("%d / %d    ·    %s    ·    %s    %s", h.cursor+1, n, choose(m.Enabled, "Вкл.", "Выкл."), m.Name, choose(m.IsNexus(), "·  Nexus", m.Version)))
	h.put("enable", choose(m.Enabled, "Отключить", "Включить"))
}
func (h *hub) packIndex(id string) int {
	for n, m := range h.items {
		if m.ID == id {
			return n
		}
	}
	return -1
}

func (h *hub) containerPack() {
	h.localPack(mods.ContainerID, mods.AddContainerSounds, "Добавляем звуки K1…",
		"Звуки ящика и шкафа включены. Проверьте конфликты модов.")
}

func (h *hub) passagePack() {
	h.localPack(mods.PassageID, mods.AddPassageLight, "Добавляем свет у лифта…",
		"Свет у лифта включён. Проверьте конфликты модов.")
}

func (h *hub) offerStockSet() {
	h.work("Подбираем материалы K1…", true, func(ctx context.Context, s session, _ func(int, string)) (func(), error) {
		plan, err := s.planStock(ctx)
		return func() {
			h.message("Проверка материалов завершена")
			if len(plan.ids) == 0 {
				alert(h.hwnd, plan.message(), 0x40)
				return
			}
			if !alert(h.hwnd, plan.message(), 0x124) {
				return
			}
			h.work("Создаём материалы K1…", true, func(ctx context.Context, s session, _ func(int, string)) (func(), error) {
				added, err := s.addStock(ctx, plan)
				return func() {
					if len(added) == 0 {
						h.message("Новых совместимых материалов нет")
						return
					}
					h.cursor = h.packIndex(added[0].ID)
					h.show(addons)
					h.message(fmt.Sprintf("Добавлено материалов K1 — %d из %d", len(added), len(plan.ids)))
				}, err
			})
		}, err
	})
}

func (h *hub) localPack(id string, install func(string) (mods.Entry, error), title, done string) {
	// Jump to an existing import, even one the player disabled. Never
	// replace or re-enable a mod based on its ID alone.
	if n := h.packIndex(id); n >= 0 {
		h.cursor = n
		h.show(addons)
		return
	}
	h.work(title, false, func(_ context.Context, s session, _ func(int, string)) (func(), error) {
		_, err := install(s.root)
		return func() {
			h.cursor = h.packIndex(id)
			h.show(addons)
			h.message(done)
		}, err
	})
}

func (h *hub) importMod(path string) {
	h.work("Проверяем файлы мода…", false, func(_ context.Context, s session, _ func(int, string)) (func(), error) {
		entry, err := mods.Import(s.root, path)
		return func() {
			h.cursor = len(h.items) - 1
			h.refreshMods()
			h.message("Добавлен мод " + entry.Name)
		}, err
	})
}
func (h *hub) editMod(key string) {
	if len(h.items) == 0 {
		return
	}
	entry, position := h.items[h.cursor], h.cursor
	if key == "remove" && !alert(h.hwnd, "Удалить копию «"+entry.Name+"» из лаунчера? Исходный пакет останется на диске.", 0x124) {
		return
	}
	h.work("Обновляем список модов…", false, func(_ context.Context, s session, _ func(int, string)) (func(), error) {
		var err error
		switch key {
		case "remove":
			err = mods.Remove(s.root, entry.ID)
		case "enable":
			err = mods.SetEnabled(s.root, entry.ID, !entry.Enabled)
		case "earlier":
			err = mods.Move(s.root, entry.ID, -1)
			position--
		case "later":
			err = mods.Move(s.root, entry.ID, 1)
			position++
		}
		return func() { h.cursor = position; h.refreshMods(); h.message("Список модов обновлён") }, err
	})
}
