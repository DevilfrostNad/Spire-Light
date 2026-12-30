package main

import (
	"context"

	"spirelight/desktop"
)

const k1rURL = "https://www.nexusmods.com/kotor/mods/54?tab=files"

func (h *hub) restorationPage() {
	h.head(restoration, "KotOR 1 Restoration", "K1R 1.2    /    Вырезанные сцены, диалоги и задания    ·    Экспериментально")
	h.txt(restoration, "", "1. Подготовьте отдельную копию чистой английской KOTOR I.", 264, 152, 686, 26, 16, snow, true)
	h.txt(restoration, "", "2. Установите в неё K1R по инструкции авторов. Не добавляйте K1CP и перевод.", 264, 183, 686, 26, 16, soft, false)
	h.txt(restoration, "", "3. Выберите папку этой копии и включите K1R. Начните новую игру.", 264, 214, 686, 26, 16, soft, false)
	h.btn(restoration, "", "Мод на Nexus  ↗", 264, 258, 205, 42, "accent", func() { browse(h.hwnd, k1rURL) })
	h.btn(restoration, "", "Инструкция  ↗", 481, 258, 196, 42, "", func() { browse(h.hwnd, "https://deadlystream.com/files/file/558-kotor-1-restoration/") })
	h.btn(restoration, "", "Выбрать копию…", 689, 258, 261, 42, "accent", func() {
		if dir := desktop.Folder(h.hwnd, "Папка KOTOR I с установленным K1R"); dir != "" {
			h.activateK1R(dir, false)
		}
	})
	h.line(restoration, "k1rPath", "", 317)
	h.txt(restoration, "k1rState", "", 264, 354, 686, 29, 18, ice, true)
	h.txt(restoration, "", "При отключении вернутся прежняя папка игры и её сохранения.", 264, 401, 686, 26, 16, soft, false)
	h.txt(restoration, "", "Проверка файлов не гарантирует прохождение всех заданий.", 264, 430, 686, 26, 15, soft, false)
	h.btn(restoration, "", "Назад к модам", 264, 490, 197, 43, "", func() { h.show(addons) })
	h.btn(restoration, "k1rOff", "Отключить K1R", 473, 490, 218, 43, "", func() {
		h.change(func(s *session) { s.p.K1R = false })
	})
	h.btn(restoration, "k1rOn", "Включить K1R", 703, 490, 247, 43, "accent", func() {
		dir := h.s.p.K1RPath
		if dir == "" {
			dir = desktop.Folder(h.hwnd, "Папка KOTOR I с установленным K1R")
		}
		if dir != "" {
			h.activateK1R(dir, true)
		}
	})
}

func (h *hub) activateK1R(path string, enable bool) {
	h.work("Проверяем K1R и таблицу заданий…", false, func(_ context.Context, s session, _ func(int, string)) (func(), error) {
		s.p.K1RPath = path
		s.p.K1R = enable
		var err error
		if enable {
			err = s.prepareK1R()
		} else {
			err = s.checkK1R(path)
		}
		if err != nil {
			return nil, err
		}
		return func() {
			h.change(func(next *session) { next.p.K1RPath = path; next.p.K1R = enable })
			if h.s.p.K1RPath == path && h.s.p.K1R == enable {
				h.message(choose(enable, "K1R включён. Начните новую кампанию.", "Копия проверена. Нажмите «Включить K1R»."))
			}
		}, nil
	})
}
