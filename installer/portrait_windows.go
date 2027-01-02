package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"spirelight/compare"
	"spirelight/mods"
)

type playerMaterial struct {
	key, name, label, id string
	subject              compare.Subject
	add                  func(string) (mods.Entry, error)
}

var playerMaterials = [...]playerMaterial{
	{"pfhc01", "PFHC01", "Волосы, кожа и глаза", mods.PFHC01ID, compare.PFHC01, mods.AddPFHC01},
	{"pmhb05", "PMHB05", "Волосы, кожа и глаза", mods.PMHB05ID, compare.PMHB05, mods.AddPMHB05},
	{"pfha01", "PFHA01", "Чёлка, кожа и глаза", mods.PFHA01ID, compare.PFHA01, mods.AddPFHA01},
}

// The stock hair material is independent of the external head comparison.
var carthHairMaterial = playerMaterial{
	key: "carthHair", name: "волос Карта", id: mods.CarthHairID, add: mods.AddCarthHair,
}

func (h *hub) portraitPage() {
	// show hides these controls on page changes. refreshPortrait reveals
	// the appropriate combination after refreshMods reads the catalog.
	const portraitChoice = -2
	h.head(portraits, "Портреты   /   До и после", "Эндар Спайр    ·    Одна камера и те же настройки освещения")
	h.sub(portraits, "До   ·   KOTOR I в KJK без Override, K1R и других дополнений", 143)
	h.txt(portraits, "portraitPlan", "", 264, 172, 686, 24, 17, ice, true)
	h.txt(portraits, "portraitMaps", "", 264, 197, 686, 24, 15, soft, false)
	h.txt(portraits, "carthPlan", "", 264, 222, 686, 24, 15, soft, false)
	h.txt(portraitChoice, "labelCarthHair", "Маска и рельеф волос", 264, 252, 220, 28, 16, snow, false)
	h.btn(portraitChoice, "updateCarthHair", "Обновить волосы Карта", 264, 248, 220, 36, "accent", func() {
		h.updatePlayerHead(carthHairMaterial)
	})
	h.btn(portraits, "runCarthHair", "Сравнить волосы", 494, 248, 251, 36, "", func() {
		h.captureModel(compare.CarthHair, compare.NoUniform)
	})
	h.btn(portraits, "runCarth", "Сравнить Карта", 762, 248, 188, 36, "", func() {
		h.captureModel(compare.Carth, compare.NoUniform)
	})
	h.btn(portraits, carthHairMaterial.key, "", 264, 290, 220, 36, "", func() {
		h.localPack(carthHairMaterial.id, carthHairMaterial.add, "Готовим материал волос Карта…", "Для исходной головы Карта. Включите «Кожа, глаза и волосы».")
	})
	h.btn(portraits, "traskHair", "", 494, 290, 220, 36, "", func() {
		h.localPack(mods.TraskHairID, mods.AddTraskHair, "Готовим маску Траска…", "Маска для исходной головы Траска. Включите «Кожа, глаза и волосы».")
	})
	h.btn(portraits, "maskFill", "", 724, 290, 226, 36, "", func() {
		h.change(func(s *session) { s.p.MaskFill = !s.p.MaskFill })
	})
	h.txt(portraits, "maskStatus", "", 685, 457, 265, 24, 15, soft, false)
	for j, m := range playerMaterials {
		y := 332 + 41*j
		h.btn(portraits, m.key, "", 264, y, 220, 36, "", func() {
			h.localPack(m.id, m.add, "Готовим материал "+m.name+"…", "Материал для исходной головы "+m.name+". Статус в отчёте о конфликтах.")
		})
		h.txt(portraitChoice, "label"+m.name, m.name+"   ·   "+m.label, 494, y+5, 251, 26, 16, snow, false)
		h.btn(portraitChoice, "update"+m.name, "Обновить "+m.name, 494, y, 251, 36, "accent", func() {
			h.updatePlayerHead(m)
		})
		h.btn(portraits, "run"+m.name, "Сравнить "+m.name, 762, y, 188, 36, "", func() {
			h.captureModel(m.subject, compare.NoUniform)
		})
	}
	h.txt(portraits, "", "Три запуска без сохранений. Отчёт в User\\Comparisons.", 264, 457, 415, 24, 15, soft, false)
	h.btn(portraits, "", "К выбору моделей", 264, 490, 172, 43, "", func() { h.show(models) })
	h.btn(portraits, "", "К графике", 446, 490, 122, 43, "", func() { h.show(video) })
	h.btn(portraits, "", "Папка сравнений", 578, 490, 174, 43, "", func() {
		dir := filepath.Join(h.root, "User", "Comparisons")
		if err := plain(h.root, "User/Comparisons"); err != nil {
			h.fail(err)
			return
		}
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			h.message("Сначала создайте сравнение")
			return
		}
		browse(h.hwnd, dir)
	})
	h.btn(portraits, "runPortrait", "Сравнить Траска", 762, 490, 188, 43, "accent", h.capturePortrait)
}

func (h *hub) refreshPortrait() {
	h.active[h.fields["modelSpeech"]] = h.modelSpeech
	h.active[h.fields["modelLids"]] = h.modelLids
	h.put("modelSpeech", "Речь  ·  "+choose(h.modelSpeech, "Вкл.", "Выкл."))
	h.put("modelLids", "Веки  ·  "+choose(h.modelLids, "Вкл.", "Выкл."))
	if h.page != portraits {
		return
	}
	h.active[h.fields["maskFill"]] = h.s.shaders().Masked
	status := choose(h.s.p.MaskFill, choose(h.s.faceFill(), "Вкл.", "На паузе"), "Выкл.")
	h.put("maskFill", "Свет по маскам  ·  "+status)
	hint := "Маски для исходных голов"
	if !h.s.effective().portraits {
		hint = "Включите материалы"
	} else if h.s.p.MaskFill && !h.s.faceFill() {
		hint = "Нужен свет на лицах"
	} else if !h.s.allowStockCarth() && !h.s.allowStockTrask() {
		hint = "Обе маски на паузе"
	} else if !h.s.allowStockCarth() {
		hint = "Маска Карта на паузе"
	} else if !h.s.allowStockTrask() {
		hint = "Маска Траска на паузе"
	}
	h.put("maskStatus", hint)
	p := h.s.portraitPlan()
	h.put("portraitPlan", p.description())
	info := fmt.Sprintf("Траск   ·   Дополнительных карт — %d. Оба кадра используют Enhanced и PBR.", p.maps)
	if p.mask && !p.materials {
		info = "Чтобы применить маску Траска, включите «Кожа, глаза и волосы» в графике."
		if !h.s.base.Enhanced {
			info = "Для маски Траска нужен движок Spire Light с поддержкой материалов."
		}
	}
	h.put("portraitMaps", info)
	var active uintptr
	if p.available() {
		active = 1
	}
	enableWin.Call(h.fields["runPortrait"], active)
	var playerHead uintptr
	if h.s.base.Enhanced {
		playerHead = 1
	}
	for _, m := range playerMaterials {
		update := h.playerUpdateIndex(m) >= 0
		visible(h.fields["label"+m.name], !update)
		visible(h.fields["update"+m.name], update)
		enableWin.Call(h.fields["run"+m.name], playerHead)
	}
	var carth uintptr
	if h.s.carthPlan().available() {
		carth = 1
	}
	h.put("carthPlan", choose(carth != 0, "Карт   ·   Волосы на исходной голове и отдельно новая голова с исходной одеждой.",
		"Карт   ·   Волосы на исходной голове. Для новой головы выберите модель и текстуру."))
	updateHair := h.playerUpdateIndex(carthHairMaterial) >= 0
	visible(h.fields["labelCarthHair"], !updateHair)
	visible(h.fields["updateCarthHair"], updateHair)
	enableWin.Call(h.fields["runCarthHair"], playerHead)
	enableWin.Call(h.fields["runCarth"], carth)
}

func (h *hub) playerUpdateIndex(m playerMaterial) int {
	i := h.packIndex(m.id)
	name := "Spire Light - " + m.name
	if m.id == mods.CarthHairID {
		name = "Spire Light - Carth - Hair"
	}
	if i < 0 || h.items[i].Version != "0.1.0" || h.items[i].Name != name {
		return -1
	}
	return i
}

func (h *hub) updatePlayerHead(m playerMaterial) {
	if h.demo || h.busy || h.page != portraits {
		return
	}
	i := h.playerUpdateIndex(m)
	if i < 0 {
		return
	}
	shown := h.items[i]
	prompt := "Обновить материал " + m.name + " с " + shown.Version + " до 0.2.0?\n\n"
	if m.id == mods.CarthHairID {
		prompt += "Маска останется прежней. Карта нормалей добавит рельеф волосам на исходной голове Карта.\n\n"
	}
	prompt += "Порядок модов и состояние пакета сохранятся. Профили с этой же копией пакета перейдут на новую версию."
	if !alert(h.hwnd, prompt, 0x124) {
		return
	}
	h.work("Обновляем материал "+m.name+"…", false, func(_ context.Context, s session, _ func(int, string)) (func(), error) {
		// runJob checks the game is closed. Recheck the selection here;
		// UpdatePlayerHead verifies the original files under the catalog lock.
		items, err := mods.List(s.root)
		if err != nil {
			return nil, err
		}
		if i >= len(items) || items[i] != shown {
			return nil, fmt.Errorf("Список модов изменился. Проверьте материал %s и повторите обновление.", m.name)
		}
		entry, err := mods.UpdatePlayerHead(s.root, shown.ID)
		return func() {
			if entry.Enabled {
				h.clearMeasurement()
			}
			title := choose(m.id == mods.CarthHairID, "Материал "+m.name, m.name)
			h.message(title + " обновлён до " + entry.Version + "   ·   " + choose(entry.Enabled, "Включён", "Отключён"))
		}, err
	})
}

func (h *hub) capturePortrait() {
	h.captureModel(compare.Trask, compare.NoUniform)
}

func (h *hub) uniformPage() {
	h.head(uniforms, "Экипировка и дроиды", "Улучшенный свет и PBR   ·   Замена модели или текстуры отключает её отделку")
	h.txt(uniforms, "", "Форма Республики", 264, 136, 430, 25, 18, snow, true)
	h.txt(uniforms, "", "Наплечники, пояс и наручи мужской формы.", 264, 160, 435, 25, 16, soft, false)
	h.btn(uniforms, "republicTrim", "", 714, 139, 236, 43, "", func() {
		h.localPack(mods.RepublicTrimID, mods.AddRepublicTrim, "Готовим отделку формы…", "Отделка для исходной формы. Статус в отчёте о конфликтах.")
	})
	h.txt(uniforms, "", "Броня ситхов", 264, 187, 430, 25, 18, snow, true)
	h.txt(uniforms, "", "Блики на пластинах и шлеме солдат, вариант 03.", 264, 211, 435, 25, 16, soft, false)
	h.btn(uniforms, "sithPlate", "", 714, 190, 236, 43, "", func() {
		h.localPack(mods.SithPlateID, mods.AddSithPlate, "Готовим материал брони…", "Броня для варианта 03. Статус в отчёте о конфликтах.")
	})
	h.txt(uniforms, "", "Боевой дроид", 264, 238, 430, 25, 18, snow, true)
	h.txt(uniforms, "", "Панели и шарниры стражей Дантуина, вариант 04.", 264, 262, 445, 25, 16, soft, false)
	h.btn(uniforms, "warDroid", "", 714, 241, 236, 43, "", func() {
		h.localPack(mods.WarDroidID, mods.AddWarDroid, "Готовим покрытие дроида…", "Покрытие для варианта 04. Статус в отчёте о конфликтах.")
	})
	h.txt(uniforms, "", "Костюм Бастилы", 264, 289, 430, 25, 18, snow, true)
	h.txt(uniforms, "", "Рельеф ткани, кожаных вставок и отделка пояса.", 264, 313, 445, 25, 16, soft, false)
	h.btn(uniforms, "bastilaSuit", "", 714, 292, 236, 43, "", func() {
		h.localPack(mods.BastilaSuitID, mods.AddBastilaSuit, "Готовим отделку костюма…", "Отделка костюма Бастилы. Статус в отчёте о конфликтах.")
	})
	h.txt(uniforms, "", "Бластерная винтовка", 264, 340, 430, 25, 18, snow, true)
	h.txt(uniforms, "", "Рельеф корпуса и матовая рукоять, вариант 001.", 264, 364, 445, 25, 16, soft, false)
	h.btn(uniforms, "blasterRifle", "", 714, 343, 236, 43, "", func() {
		h.localPack(mods.BlasterRifleID, mods.AddBlasterRifle, "Готовим отделку винтовки…", "Отделка для варианта 001. Статус в отчёте о конфликтах.")
	})
	h.sub(uniforms, "Republic Soldier Fix    ·    JCarter426", 394)
	h.txt(uniforms, "uniformStatus", "", 264, 419, 686, 28, 17, ice, true)
	h.line(uniforms, "", "Сравнение формы на Траске и солдате. Профиль и сохранения не меняются.", 450)
	h.btn(uniforms, "", "К каталогу", 264, 491, 172, 42, "", func() { h.show(catalog) })
	h.btn(uniforms, "compareMale", "Мужская форма", 448, 491, 245, 42, "accent", func() { h.captureModel(compare.Trask, compare.MaleUniform) })
	h.btn(uniforms, "compareFemale", "Женская форма", 705, 491, 245, 42, "accent", func() { h.captureModel(compare.Trask, compare.FemaleUniform) })
}

func (h *hub) captureModel(subject compare.Subject, uniform compare.Uniform) {
	h.work("Готовим сравнение моделей…", true, func(ctx context.Context, s session, report func(int, string)) (func(), error) {
		file, err := s.runPortrait(ctx, subject, uniform, report)
		return func() {
			h.message("Сравнение готово. Перетащите разделитель.")
			browse(h.hwnd, file)
		}, err
	})
}
