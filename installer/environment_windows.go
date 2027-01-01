package main

import "spirelight/mods"

func (h *hub) environmentPage() {
	h.head(environments, "Окружение", "Отдельные пакеты KOTOR I   ·   Ставятся из лаунчера без загрузки")
	h.sub(environments, "Коррибан   /   Долина тёмных лордов", 149)
	h.txt(environments, "", "Лёгкая дымка за колоннами и у дальних скал.", 264, 185, 460, 28, 16, soft, false)
	h.btn(environments, "valleyHaze", "Добавить Коррибан", 734, 161, 216, 45, "accent", func() {
		h.localPack(mods.ValleyID, mods.AddValleyHaze, "Добавляем дымку Коррибана…", "Дымка Коррибана включена")
	})
	h.sub(environments, "Татуин   /   Море Дюн", 246)
	h.txt(environments, "", "Тёплый свет над песком у горизонта.", 264, 282, 460, 28, 16, soft, false)
	h.btn(environments, "duneHaze", "Добавить Татуин", 734, 258, 216, 45, "accent", func() {
		h.localPack(mods.DunesID, mods.AddDuneHaze, "Добавляем дымку Татуина…", "Дымка Татуина включена")
	})
	h.line(environments, "", "Для дымки выберите Enhanced, объёмный свет выше нуля и TAA либо FSR.", 351)
	h.line(environments, "", "Отключить или переместить каждый пакет можно в списке модов.", 385)
	h.line(environments, "", "Дымка Дантуина по-прежнему включается отдельно в разделе «Моды».", 419)
	h.btn(environments, "", "К модам", 264, 490, 180, 43, "", func() { h.show(addons) })
	h.btn(environments, "", "К графике", 456, 490, 180, 43, "", func() { h.show(video) })
}
