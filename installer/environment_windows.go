package main

import "spirelight/mods"

func (h *hub) environmentPage() {
	h.head(environments, "Окружение", "Отдельные пакеты KOTOR I   ·   Ставятся из лаунчера без загрузки")
	h.txt(environments, "", "Коррибан   /   Долина тёмных лордов", 264, 145, 460, 26, 18, snow, true)
	h.txt(environments, "", "Лёгкая дымка за колоннами и у дальних скал.", 264, 171, 460, 28, 16, soft, false)
	h.btn(environments, "valleyHaze", "Добавить Коррибан", 734, 146, 216, 42, "accent", func() {
		h.localPack(mods.ValleyID, mods.AddValleyHaze, "Добавляем дымку Коррибана…", "Дымка Коррибана включена")
	})
	h.txt(environments, "", "Татуин   /   Море Дюн", 264, 209, 460, 26, 18, snow, true)
	h.txt(environments, "", "Тёплый свет над песком у горизонта.", 264, 235, 460, 28, 16, soft, false)
	h.btn(environments, "duneHaze", "Добавить Татуин", 734, 210, 216, 42, "accent", func() {
		h.localPack(mods.DunesID, mods.AddDuneHaze, "Добавляем дымку Татуина…", "Дымка Татуина включена")
	})
	h.txt(environments, "", "Кашиик   /   Великий помост", 264, 273, 460, 26, 18, snow, true)
	h.txt(environments, "", "Холодная дымка за тёплыми огнями помоста.", 264, 299, 460, 28, 16, soft, false)
	h.btn(environments, "walkwayLight", "Добавить помост", 734, 274, 216, 42, "accent", func() {
		h.localPack(mods.WalkwayID, mods.AddWalkwayLight, "Настраиваем свет на помосте…", "Свет на помосте включён")
	})
	h.txt(environments, "", "Кашиик   /   Верхние Земли Теней", 264, 337, 460, 26, 18, snow, true)
	h.txt(environments, "", "Рассеянный свет в просветах между ветвями.", 264, 363, 460, 28, 16, soft, false)
	h.btn(environments, "shadeLight", "Добавить лес", 734, 338, 216, 42, "accent", func() {
		h.localPack(mods.ShadeID, mods.AddShadeLight, "Настраиваем свет в лесу…", "Свет в лесу включён")
	})
	h.line(environments, "", "Для дымки выберите Enhanced, объёмный свет выше нуля и TAA либо FSR.", 411)
	h.line(environments, "", "Отключение, порядок пакетов и дымка Дантуина доступны в «Модах».", 442)
	h.btn(environments, "", "К модам", 264, 490, 180, 43, "", func() { h.show(addons) })
	h.btn(environments, "", "К графике", 456, 490, 180, 43, "", func() { h.show(video) })
}
