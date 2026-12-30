package main

import "spirelight/steamcheck"

func (h *hub) playtimePage() {
	h.head(playtime, "Время в Steam", "Учёт времени зависит от Steam. Прошлые часы добавить нельзя.")

	h.btn(playtime, "", "Назад", 784, 487, 166, 43, "", func() { h.show(home) })
	command, err := steamLaunchOptions(h.root)
	if err != nil {
		h.txt(playtime, "", err.Error(), 264, 153, 686, 31, 16, rose, false)
		h.line(playtime, "", "Для запуска игры используйте лаунчер Spire Light.", 193)
		return
	}
	h.txt(playtime, "", "1. Скопируйте строку целиком", 264, 153, 424, 33, 18, snow, true)
	field := h.edit(playtime, command, 264, 199, 686, 31)
	sendMsg.Call(field, 0xcf, 1, 0) // EM_SETREADONLY, still selectable
	h.labels[field] = [2]uintptr{snow, card}
	h.btn(playtime, "", "Скопировать команду", 701, 149, 249, 41, "accent", func() {
		if !selectSteamCommand(field, command) {
			h.message("Команда изменилась. Перезапустите лаунчер.")
			return
		}
		if !copySteamCommand(field) {
			h.message("Выделите строку и скопируйте её вручную")
			return
		}
		h.message("Команда скопирована")
	})

	h.txt(playtime, "", "2. Откройте свойства игры", 264, 249, 424, 33, 18, snow, true)
	h.btn(playtime, "", "Свойства KOTOR I", 701, 245, 249, 41, "", func() {
		browse(h.hwnd, steamcheck.PropertiesURL(steamcheck.K1))
	})
	h.line(playtime, "", "Откройте «Общие» → «Параметры запуска». Сохраните старую строку отдельно.", 294)
	h.line(playtime, "", "Вставьте вместо неё команду вместе с кавычками и %command%.", 321)

	h.sub(playtime, "3. Закройте лаунчер и нажмите «Играть» в библиотеке Steam", 363)
	h.line(playtime, "", "Игра откроется сразу с последними настройками. Проверьте часы в Steam.", 396)
	h.line(playtime, "", "Чтобы изменить настройки, откройте лаунчер через ярлык Spire Light.", 423)

	h.txt(playtime, "", "Как вернуть обычный запуск KOTOR I", 264, 468, 506, 25, 16, gold, true)
	h.txt(playtime, "", "Удалите команду или верните прежние параметры запуска", 264, 494, 506, 23, 15, soft, false)
	h.txt(playtime, "", "до переноса или удаления Spire Light.", 264, 517, 506, 23, 15, soft, false)
}

func selectSteamCommand(field uintptr, command string) bool {
	if command == "" || get(field) != command {
		return false
	}
	sendMsg.Call(field, 0xb1, 0, ^uintptr(0)) // EM_SETSEL, entire line
	return true
}

// Let the native Unicode EDIT own the copy, just as for Ctrl+C. WM_COPY
// has no return value. Check for a clipboard change without reading its data.
func copySteamCommand(field uintptr) bool {
	sequence := user32.NewProc("GetClipboardSequenceNumber")
	before, _, _ := sequence.Call()
	sendMsg.Call(field, 0x301, 0, 0) // WM_COPY
	sendMsg.Call(field, 0xb1, 0, 0)
	after, _, _ := sequence.Call()
	return before != after
}
