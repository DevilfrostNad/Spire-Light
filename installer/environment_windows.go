package main

import "spirelight/mods"

func (h *hub) environmentPage() {
	h.head(environments, "Окружение", "Отдельные пакеты KOTOR I   ·   Ставятся из лаунчера без загрузки")
	h.txt(environments, "", "Коррибан   /   Долина тёмных лордов", 264, 139, 460, 26, 18, snow, true)
	h.txt(environments, "", "Лёгкая дымка за колоннами и у дальних скал.", 264, 164, 460, 28, 16, soft, false)
	h.btn(environments, "valleyHaze", "Добавить Коррибан", 734, 140, 216, 42, "accent", func() {
		h.localPack(mods.ValleyID, mods.AddValleyHaze, "Добавляем дымку Коррибана…", "Дымка Коррибана включена")
	})
	h.txt(environments, "", "Татуин   /   Море Дюн", 264, 191, 460, 26, 18, snow, true)
	h.txt(environments, "", "Тёплый свет над песком у горизонта.", 264, 216, 460, 28, 16, soft, false)
	h.btn(environments, "duneHaze", "Добавить Татуин", 734, 192, 216, 42, "accent", func() {
		h.localPack(mods.DunesID, mods.AddDuneHaze, "Добавляем дымку Татуина…", "Дымка Татуина включена")
	})
	h.txt(environments, "", "Кашиик   /   Великий помост", 264, 243, 460, 26, 18, snow, true)
	h.txt(environments, "", "Холодная дымка за тёплыми огнями помоста.", 264, 268, 460, 28, 16, soft, false)
	h.btn(environments, "walkwayLight", "Добавить помост", 734, 244, 216, 42, "accent", func() {
		h.localPack(mods.WalkwayID, mods.AddWalkwayLight, "Настраиваем свет на помосте…", "Свет на помосте включён")
	})
	h.txt(environments, "", "Кашиик   /   Верхние Земли Теней", 264, 295, 460, 26, 18, snow, true)
	h.txt(environments, "", "Рассеянный свет в просветах между ветвями.", 264, 320, 460, 28, 16, soft, false)
	h.btn(environments, "shadeLight", "Добавить лес", 734, 296, 216, 42, "accent", func() {
		h.localPack(mods.ShadeID, mods.AddShadeLight, "Настраиваем свет в лесу…", "Свет в лесу включён")
	})
	h.txt(environments, "", "Эбеновый ястреб   /   Приборы", 264, 347, 460, 26, 18, snow, true)
	h.txt(environments, "", "Свечение штатных экранов и кнопок в Enhanced.", 264, 372, 460, 28, 16, soft, false)
	h.btn(environments, "hawkPanels", "Добавить приборы", 734, 348, 216, 42, "accent", func() {
		h.localPack(mods.HawkID, mods.AddHawkPanels, "Настраиваем свечение приборов…", "Подсветка приборов готова. Статус в отчёте о конфликтах.")
	})
	h.txt(environments, "", "Звёздная кузница   /   Консоль", 264, 399, 460, 26, 18, snow, true)
	h.txt(environments, "", "Красные индикаторы у репликатора в Enhanced.", 264, 424, 460, 28, 16, soft, false)
	h.btn(environments, "forgeConsole", "Добавить Кузницу", 734, 400, 216, 42, "accent", func() {
		h.localPack(mods.ForgeID, mods.AddForgeConsole, "Настраиваем свечение индикаторов…", "Подсветка Кузницы готова. Статус в отчёте о конфликтах.")
	})
	h.line(environments, "", "Для дымки нужны Enhanced, объёмный свет выше нуля и TAA либо FSR.", 454)
	h.txt(environments, "", "Порядок и дымка Дантуина в «Модах».", 650, 492, 300, 44, 15, soft, false)
	h.btn(environments, "", "К модам", 264, 490, 180, 43, "", func() { h.show(addons) })
	h.btn(environments, "", "К графике", 456, 490, 180, 43, "", func() { h.show(video) })
}
