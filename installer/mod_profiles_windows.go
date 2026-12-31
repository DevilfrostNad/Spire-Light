package main

import (
	"context"
	"fmt"

	"spirelight/mods"
)

func (h *hub) modProfilePage() {
	h.head(modProfiles, "Профили модов", "Сохраните набор включённых внешних модов и порядок их загрузки.")
	for i := 1; i <= mods.ProfileCount; i++ {
		y := 151 + 65*(i-1)
		h.txt(modProfiles, fmt.Sprintf("profileName%d", i), "", 264, y, 293, 44, 16, snow, true)
		h.btn(modProfiles, fmt.Sprintf("profileSave%d", i), "Запомнить", 568, y, 180, 44, "", func() { h.editProfile(i, true) })
		h.btn(modProfiles, fmt.Sprintf("profileApply%d", i), "Применить", 760, y, 190, 44, "accent", func() { h.editProfile(i, false) })
	}
	h.line(modProfiles, "", "Применение отключит остальные внешние моды. Их файлы останутся на месте.", 355)
	h.line(modProfiles, "", "Встроенная графика, модели сообщества, перевод и K1R настраиваются отдельно.", 385)
	h.line(modProfiles, "", "При изменении пакета сначала проверьте его и запомните набор заново.", 415)
	h.line(modProfiles, "", "Для временного отключения модов можно запомнить пустой набор.", 445)
	h.btn(modProfiles, "", "Назад к модам", 264, 497, 220, 43, "", func() { h.show(addons) })
}

func (h *hub) refreshProfiles() {
	if h.page != modProfiles {
		return
	}
	for i := 1; i <= mods.ProfileCount; i++ {
		var p mods.ProfileInfo
		var err error
		if !h.demo {
			p, err = mods.ProfileStatus(h.s.root, i)
		}
		label := "свободно"
		if err != nil {
			label = "ошибка чтения"
		} else if p.Present {
			label = fmt.Sprintf("модов %d", p.Count)
		}
		h.put(fmt.Sprintf("profileName%d", i), fmt.Sprintf("Профиль %d   ·   %s", i, label))
		h.put(fmt.Sprintf("profileSave%d", i), choose(p.Present, "Заменить", "Запомнить"))
		for key, ok := range map[string]bool{"profileSave": err == nil, "profileApply": err == nil && p.Present} {
			var value uintptr
			if ok && !h.busy {
				value = 1
			}
			enableWin.Call(h.fields[fmt.Sprintf("%s%d", key, i)], value)
		}
	}
}

func (h *hub) editProfile(slot int, save bool) {
	if h.demo || h.busy {
		return
	}
	p, err := mods.ProfileStatus(h.s.root, slot)
	if err != nil {
		h.fail(err)
		return
	}
	var prompt string
	if save && p.Present {
		prompt = fmt.Sprintf("Заменить профиль %d текущим набором включённых модов? Прежний список в этом профиле будет потерян.", slot)
	} else if !save {
		prompt = fmt.Sprintf("Применить профиль %d? Включено модов в профиле — %d. Остальные внешние моды отключатся. Файлы и сохранения останутся на месте.", slot, p.Count)
	}
	if prompt != "" && !alert(h.hwnd, prompt, 0x124) {
		return
	}
	h.work("Проверяем пакеты профиля…", true, func(ctx context.Context, s session, _ func(int, string)) (func(), error) {
		err := mods.EditProfile(ctx, s.root, slot, p, save)
		return func() {
			if !save {
				h.cursor = 0
				h.clearMeasurement()
			}
			h.message(fmt.Sprintf("Профиль %d %s", slot, choose(save, "сохранён", "применён")))
		}, err
	})
}
