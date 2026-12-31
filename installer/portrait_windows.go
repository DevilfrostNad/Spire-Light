package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"spirelight/compare"
)

func (h *hub) portraitPage() {
	h.head(portraits, "Траск   /   До и после", "Эндар Спайр    ·    Одна камера и одинаковый свет для обоих снимков")
	h.sub(portraits, "До   ·   Исходные модели KOTOR I в KJK", 157)
	h.txt(portraits, "", "Основная установка игры без Override, K1R и других дополнений.", 264, 190, 686, 26, 16, soft, false)
	h.txt(portraits, "portraitPlan", "", 264, 243, 686, 30, 17, ice, true)
	h.txt(portraits, "portraitMaps", "", 264, 276, 686, 25, 15, soft, false)
	h.txt(portraits, "", "На кадрах сравнивайте черты лица, линию волос, воротник и ткань.", 264, 337, 686, 25, 16, snow, false)
	h.txt(portraits, "", "Движение губ и век проверяйте во время разговора в игре.", 264, 366, 686, 25, 16, soft, false)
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
	h.btn(portraits, "runPortrait", "Сравнить кадры", 762, 490, 188, 43, "accent", h.capturePortrait)
}

func (h *hub) refreshPortrait() {
	h.active[h.fields["faceMotion"]] = h.faceMotion
	h.put("modelNote", choose(h.faceMotion, "Вкл.   ·   Для моделей Траска, Карта и Бастилы", "Выкл.   ·   Нажмите для плавной речи и движения век"))
	if h.page != portraits {
		return
	}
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
}

func (h *hub) capturePortrait() {
	h.captureModel(compare.NoUniform)
}

func (h *hub) uniformPage() {
	h.head(uniforms, "Форма Республики", "JCarter426    ·    Republic Soldier Fix    /    Сравнение с KOTOR I")
	h.txt(uniforms, "uniformStatus", "", 264, 153, 686, 30, 18, ice, true)
	h.sub(uniforms, "Траск Ульго", 207)
	h.line(uniforms, "", "Мужская форма с исправлениями наложения текстуры.", 239)
	h.sub(uniforms, "Солдат Республики", 288)
	h.line(uniforms, "", "Женская модель и текстура из одного комплекта.", 320)
	h.line(uniforms, "", "Сравнение работает и с выключенным модом. Сохранения и профиль не меняются.", 377)
	h.line(uniforms, "", "KJK запустится трижды. Локальный отчёт откроется в браузере.", 409)
	h.line(uniforms, "", "Сравните воротник, наплечники и пояс. Папка отчётов — User\\Comparisons.", 441)
	h.btn(uniforms, "", "К каталогу", 264, 491, 172, 42, "", func() { h.show(catalog) })
	h.btn(uniforms, "compareMale", "Мужская форма", 448, 491, 245, 42, "accent", func() { h.captureModel(compare.MaleUniform) })
	h.btn(uniforms, "compareFemale", "Женская форма", 705, 491, 245, 42, "accent", func() { h.captureModel(compare.FemaleUniform) })
}

func (h *hub) captureModel(uniform compare.Uniform) {
	h.work("Готовим сравнение моделей…", true, func(ctx context.Context, s session, report func(int, string)) (func(), error) {
		file, err := s.runPortrait(ctx, uniform, report)
		return func() {
			h.message("Сравнение готово. Перетащите разделитель.")
			browse(h.hwnd, file)
		}, err
	})
}
