package main

import "spirelight/discover"

func (h *hub) motionPage() {
	h.head(movement, "Движение", "Настройки применяются при следующем запуске. Боевой режим останется прежним.")
	h.sub(movement, "Постановка ног", 146)
	for n, option := range []struct{ value, label string }{
		{"", "По видимому полу"}, {"collision", "По сетке пола"}, {"off", "Без коррекции"},
	} {
		h.btn(movement, "feet-"+option.value, option.label, 264+n*234, 187, 218, 43, "", func() {
			h.change(func(s *session) { s.p.Motion.Feet = option.value })
		})
	}
	h.line(movement, "feetHint", "", 244)
	h.sub(movement, "Дополнительная физика", 291)
	h.btn(movement, "motionCloth", "", 264, 331, 328, 43, "", func() {
		h.change(func(s *session) { s.p.Motion.FreezeCloth = !s.p.Motion.FreezeCloth })
	})
	h.btn(movement, "motionSway", "", 622, 331, 328, 43, "", func() {
		h.change(func(s *session) { s.p.Motion.FreezeSway = !s.p.Motion.FreezeSway })
	})
	h.line(movement, "clothHint", "", 386)
	if h.s.speechSupport {
		h.line(movement, "", "Мимика исходных моделей Траска, Карта и Бастилы", 415)
		h.btn(movement, "smoothSpeech", "", 264, 442, 328, 39, "", func() {
			h.change(func(s *session) { s.p.Motion.Speech = !s.p.Motion.Speech })
		})
		h.btn(movement, "blink", "", 622, 442, 328, 39, "", func() {
			h.change(func(s *session) { s.p.Motion.Eyelids = !s.p.Motion.Eyelids })
		})
	} else {
		h.line(movement, "", "Колебания затрагивают пряди, края одежды, капюшоны и листву.", 416)
		h.line(movement, "", "Эффект зависит от устройства модели. Её исходная анимация сохраняется.", 446)
	}
	h.btn(movement, "", "К графике", 264, 497, 218, 43, "", func() { h.show(video) })
	h.btn(movement, "", "Сбросить движение", 498, 497, 218, 43, "", func() {
		h.change(func(s *session) { s.p.Motion = discover.Motion{} })
	})
	h.btn(movement, "", "Тест FPS", 732, 497, 218, 43, "accent", func() { h.show(speed) })
}

func (h *hub) refreshMotion() {
	m := h.s.motionOptions()
	if h.s.speechSupport {
		h.put("smoothSpeech", "Артикуляция   ·   "+choose(m.Speech, "Плавная", "Исходная"))
		h.put("blink", "Моргание   ·   "+choose(m.Eyelids, "Усиленное", "Исходное"))
		h.active[h.fields["smoothSpeech"]] = m.Speech
		h.active[h.fields["blink"]] = m.Eyelids
	}
	feet := ""
	hint := "Стопы следуют рельефу рядом с поверхностью, по которой можно идти."
	switch m.Feet {
	case "collision":
		feet = m.Feet
		hint = "Стопы следуют сетке проходимости. Мелкие неровности пола игнорируются."
	case "off":
		feet = m.Feet
		hint = "Игра оставляет положение ног из исходной анимации."
	}
	for _, v := range []string{"", "collision", "off"} {
		h.active[h.fields["feet-"+v]] = feet == v
	}
	h.put("feetHint", hint)
	h.put("motionCloth", "Плащи и мантии   ·   "+choose(m.FreezeCloth, "Выкл.", "Авто"))
	h.active[h.fields["motionCloth"]] = !m.FreezeCloth
	h.put("motionSway", "Колебания   ·   "+choose(m.FreezeSway, "Выкл.", "Вкл."))
	h.active[h.fields["motionSway"]] = !m.FreezeSway
	text := "В режиме «Авто» плащи и мантии используют настройку «Физика ткани»."
	if m.FreezeCloth {
		text = "Дополнительная физика плащей и мантий отключена для всех профилей."
	} else if h.s.settings["display.cloth"] == "off" {
		text = "В разделе «Графика» выключена физика ткани. Режим «Авто» учитывает это."
	}
	h.put("clothHint", text)
}
