package main

import "context"

var detailRows = []struct {
	key, title, hint string
	field            func(*modelDetail) *bool
}{
	{"detailPeople", "Персонажи и одежда", "Сравните лицо Траска и воротник формы.", func(d *modelDetail) *bool { return &d.People }},
	{"detailArmor", "Броня", "Проверьте контуры наплечников и пластин.", func(d *modelDetail) *bool { return &d.Armor }},
	{"detailWeapons", "Оружие", "Рассмотрите ствол и корпус бластера.", func(d *modelDetail) *bool { return &d.Weapons }},
	{"detailDroids", "Дроиды", "Посмотрите на округлые части корпуса.", func(d *modelDetail) *bool { return &d.Droids }},
}

func (h *hub) detailPage() {
	h.head(detail, "Детализация моделей", "Детализация может снизить частоту кадров. Начните с одной группы моделей.")
	for n, row := range detailRows {
		y := 157 + n*63
		h.btn(detail, row.key, "", 264, y, 281, 47, "", func() {
			h.changeDetail(func(d *modelDetail) {
				v := row.field(d)
				*v = !*v
			})
		})
		h.txt(detail, "", row.hint, 563, y, 387, 47, 15, soft, false)
	}
	h.txt(detail, "detailNote", "", 264, 413, 686, 27, 16, ice, false)
	h.btn(detail, "detailViewer", "3D-пример", 264, 446, 182, 37, "small", func() {
		path, err := prepareDetailViewer(h.root)
		if err != nil {
			h.fail(err)
			return
		}
		browse(h.hwnd, path)
		h.message("Учебные модели для сравнения · User\\Tools")
	})
	h.btn(detail, "", "Сравнить Траска", 458, 446, 240, 37, "small", func() { h.show(portraits) })
	h.btn(detail, "detailReport", "Отчёт за последний запуск", 710, 446, 240, 37, "small", func() {
		h.work("Проверяем журнал KJK…", false, func(_ context.Context, s session, _ func(int, string)) (func(), error) {
			report, err := lastDetailReport(s.root)
			return func() {
				h.message("Проверка журнала завершена")
				alert(h.hwnd, report, 0x40)
			}, err
		})
	})
	h.btn(detail, "", "К графике", 264, 494, 182, 43, "", func() { h.show(video) })
	h.btn(detail, "detailNone", "Выключить все", 458, 494, 240, 43, "", func() {
		h.changeDetail(func(d *modelDetail) { *d = modelDetail{} })
	})
	h.btn(detail, "detailAll", "Включить все", 710, 494, 240, 43, "accent", func() {
		h.changeDetail(func(d *modelDetail) {
			*d = modelDetail{People: true, Armor: true, Weapons: true, Droids: true}
		})
	})
}

func (h *hub) changeDetail(change func(*modelDetail)) {
	if !h.s.base.Enhanced {
		return
	}
	h.change(func(s *session) { change(&s.p.Detail) })
}

func (h *hub) refreshDetail() {
	available := h.s.base.Enhanced
	detail, geometry := h.s.effectiveDetail()
	paused := false
	var enabled uintptr
	if available && !h.busy {
		enabled = 1
	}
	for _, row := range detailRows {
		on := *row.field(&detail)
		status := choose(on, "Вкл.", "Выкл.")
		if !on && available && *row.field(&h.s.p.Detail) {
			status = "Пауза"
			paused = true
		}
		b := h.fields[row.key]
		h.active[b] = on
		h.put(row.key, row.title+"   ·   "+status)
		enableWin.Call(b, enabled)
	}
	enableWin.Call(h.fields["detailAll"], enabled)
	enableWin.Call(h.fields["detailNone"], enabled)
	enableWin.Call(h.fields["detailReport"], enabled)

	note := "Режим «Персонажи и одежда» заменит базовое сглаживание моделей."
	hint := "В лёгком режиме материалы Lite, в остальных — Full."
	if !available {
		note = "Для детализации нужна сборка движка Spire Light."
	} else if detail.People {
		h.active[h.fields["mesh"]] = false
		h.put("mesh", "Замещено")
		note = "Режим «Персонажи и одежда» заменил сглаживание. Настройка сохранена."
		hint = "Для сглаживания отключите «Персонажи и одежда»."
		if detail.stockPeople {
			note = "Детализируются исходные головы и одежда. У заменённых моделей своя сетка."
			hint = "Сетки импортированных голов и одежды сохранены."
		} else if detail.stockHeads {
			note = "Детализируются исходные головы и одежда. У заменённых голов своя сетка."
			hint = "Сетки импортированных голов сохранены."
		}
	} else if h.s.p.Geometry && !geometry {
		h.active[h.fields["mesh"]] = false
		h.put("mesh", "Пауза")
		hint = "Сглаживание на паузе из-за замены моделей."
	} else if h.s.p.Detail.People {
		hint = "Детализация персонажей на паузе из-за замены."
	}
	if available && h.s.stockGearSupport {
		note = "Детализация действует только на исходные модели. Сетки из модов сохраняются."
	} else if paused {
		note = "Детализация групп с заменёнными моделями на паузе. Выбор сохранён."
	}
	h.put("detailNote", note)
	h.put("detailHint", hint)
}
