package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"spirelight/compare"
	"spirelight/mods"
)

func (h *hub) portraitPage() {
	h.head(portraits, "Портреты   /   До и после", "Эндар Спайр    ·    Одна камера и те же настройки освещения")
	h.sub(portraits, "До   ·   Исходные модели KOTOR I в KJK", 157)
	h.txt(portraits, "", "Основная установка игры без Override, K1R и других дополнений.", 264, 190, 686, 26, 16, soft, false)
	h.txt(portraits, "portraitPlan", "", 264, 243, 686, 30, 17, ice, true)
	h.txt(portraits, "portraitMaps", "", 264, 276, 686, 25, 15, soft, false)
	h.txt(portraits, "carthPlan", "", 264, 319, 485, 29, 16, snow, false)
	h.btn(portraits, "runCarth", "Сравнить Карта", 762, 310, 188, 43, "", func() {
		h.captureModel(compare.Carth, compare.NoUniform)
	})
	h.btn(portraits, "carthHair", "", 264, 361, 220, 40, "", func() {
		h.localPack(mods.CarthHairID, mods.AddCarthHair, "Добавляем маску волос…", "Маска только для исходной головы. Включите материалы портретов.")
	})
	h.btn(portraits, "maskFill", "", 494, 361, 240, 40, "", func() {
		h.change(func(s *session) { s.p.MaskFill = !s.p.MaskFill })
	})
	h.txt(portraits, "maskStatus", "", 746, 366, 204, 27, 15, soft, false)
	h.txt(portraits, "", "KJK запустится трижды. Отчёт откроется в браузере на этом компьютере.", 264, 417, 686, 24, 15, soft, false)
	h.txt(portraits, "", "Снимки останутся в User\\Comparisons. Сохранения игры не используются.", 264, 443, 686, 24, 15, soft, false)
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
	hint := "Для исходной головы"
	if !h.s.effective().portraits {
		hint = "Включите материалы"
	} else if !h.s.allowStockCarth() {
		hint = "Маска Карта на паузе"
	} else if h.s.p.MaskFill && !h.s.faceFill() {
		hint = "Нужен свет на лицах"
	}
	h.put("maskStatus", hint)
	p := h.s.portraitPlan()
	h.put("portraitPlan", p.description())
	info := fmt.Sprintf("Дополнительных карт материалов — %d. Оба кадра используют Enhanced и PBR.", p.maps)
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
	var carth uintptr
	if h.s.carthPlan().available() {
		carth = 1
	}
	h.put("carthPlan", choose(carth != 0, "Карт   ·   Новая голова с исходной одеждой", "Карт   ·   Подключите голову и текстуру в моделях"))
	enableWin.Call(h.fields["runCarth"], carth)
}

func (h *hub) capturePortrait() {
	h.captureModel(compare.Trask, compare.NoUniform)
}

func (h *hub) uniformPage() {
	h.head(uniforms, "Одежда, броня и дроиды", "Улучшенный свет и PBR   ·   При замене модели или её текстуры отделка отключается")
	h.txt(uniforms, "", "Форма Республики", 264, 139, 430, 25, 18, snow, true)
	h.txt(uniforms, "", "Наплечники, пояс и наручи мужской формы.", 264, 163, 435, 25, 16, soft, false)
	h.btn(uniforms, "republicTrim", "", 714, 142, 236, 43, "", func() {
		h.localPack(mods.RepublicTrimID, mods.AddRepublicTrim, "Готовим отделку формы…", "Отделка для исходной формы. Статус в отчёте о конфликтах.")
	})
	h.txt(uniforms, "", "Броня ситхов", 264, 193, 430, 25, 18, snow, true)
	h.txt(uniforms, "", "Блики на пластинах и шлеме солдат, вариант 03.", 264, 217, 435, 25, 16, soft, false)
	h.btn(uniforms, "sithPlate", "", 714, 196, 236, 43, "", func() {
		h.localPack(mods.SithPlateID, mods.AddSithPlate, "Готовим материал брони…", "Броня для варианта 03. Статус в отчёте о конфликтах.")
	})
	h.txt(uniforms, "", "Боевой дроид", 264, 247, 430, 25, 18, snow, true)
	h.txt(uniforms, "", "Панели и шарниры стражей Дантуина, вариант 04.", 264, 271, 445, 25, 16, soft, false)
	h.btn(uniforms, "warDroid", "", 714, 250, 236, 43, "", func() {
		h.localPack(mods.WarDroidID, mods.AddWarDroid, "Готовим покрытие дроида…", "Покрытие для варианта 04. Статус в отчёте о конфликтах.")
	})
	h.txt(uniforms, "", "Костюм Бастилы", 264, 301, 430, 25, 18, snow, true)
	h.txt(uniforms, "", "Рельеф ткани, кожаных вставок и отделка пояса.", 264, 325, 445, 25, 16, soft, false)
	h.btn(uniforms, "bastilaSuit", "", 714, 304, 236, 43, "", func() {
		h.localPack(mods.BastilaSuitID, mods.AddBastilaSuit, "Готовим отделку костюма…", "Отделка костюма Бастилы. Статус в отчёте о конфликтах.")
	})
	h.sub(uniforms, "Republic Soldier Fix    ·    JCarter426", 355)
	h.txt(uniforms, "uniformStatus", "", 264, 382, 686, 30, 18, ice, true)
	h.line(uniforms, "", "Мужская форма на Траске, женская на солдате. Мод можно оставить выключенным.", 415)
	h.line(uniforms, "", "Сохранения и профиль не меняются. Три запуска KJK. Отчёт откроется в браузере.", 445)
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
