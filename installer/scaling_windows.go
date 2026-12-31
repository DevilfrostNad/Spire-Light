package main

import "strings"

// KJK 0.26.1 uses display.msaa for both the reconstruction method and tier.
// The Spire build ships FSR 3.1. Do not offer DLSS or relabel external AA modes.
var scaleModes = []struct{ value, label string }{
	{"taa", "TAA · Исходное"},
	{"fsr_native", "FSR · Исходное"},
	{"fsr_quality", "FSR · Качество"},
	{"fsr_balanced", "FSR · Баланс"},
	{"fsr_performance", "FSR · Скорость"},
	{"fsr_ultra_performance", "FSR · Макс. скорость"},
}

var frameLimit = graphicOption{"display.frame_limit", "Лимит FPS", []string{"0", "30", "40", "60", "90", "120", "144"}, []string{"Выкл.", "30", "40", "60", "90", "120", "144"}}

func selectedScale(aa string) string {
	for _, mode := range scaleModes {
		if mode.value == strings.TrimSpace(aa) {
			return mode.label
		}
	}
	return ""
}

func (s *session) setScale(aa string) {
	if selectedScale(aa) == "" {
		return
	}
	s.settings["display.msaa"] = aa
	s.settings["display.preset"] = "custom"
}

// MSAA uses a different transparency path. Keep values for single-sample
// effects intact so selecting native TAA can use them again.
func (s *session) useMSAA() {
	s.settings["display.msaa"] = "4"
	s.settings["display.frame_gen"] = "off"
	s.settings["display.preset"] = "custom"
}

func (s *session) generating() bool {
	switch strings.ToLower(strings.TrimSpace(s.settings["display.frame_gen"])) {
	case "fsr3", "fsr", "true", "on", "1":
		return true
	}
	return false
}

// An unknown AA choice may be multisampled. Allow turning generation off
// unconditionally, but don't replace a manually configured AA mode.
func (s *session) toggleGeneration() bool {
	if s.generating() {
		s.settings["display.frame_gen"] = "off"
	} else if selectedScale(s.settings["display.msaa"]) != "" {
		s.settings["display.frame_gen"] = "fsr3"
	} else {
		return false
	}
	s.settings["display.preset"] = "custom"
	return true
}

func (s *session) nextLimit() {
	s.settings[frameLimit.key] = fallback(s.settings[frameLimit.key], "0")
	s.cycleGraphic(frameLimit)
}

func (s *session) portable60() {
	s.setScale("fsr_quality")
	s.settings["display.frame_limit"] = "60"
	s.settings["display.frame_gen"] = "off"
	s.settings["display.effects"] = "low"
}

func (h *hub) scalingPage() {
	h.head(scaling, "Масштаб и кадры", "Чем ниже внутреннее разрешение, тем меньше нагрузка и мягче мелкие детали.")
	for i, m := range scaleModes {
		h.btn(scaling, "scale_"+m.value, m.label, 264+i%3*232, 153+i/3*53, 222, 43, "", func() {
			h.change(func(s *session) { s.setScale(m.value) })
		})
	}
	h.pair(scaling, "gen", "Генерация кадров", 264, 273, 328, func() {
		if !h.s.generating() && selectedScale(h.s.settings["display.msaa"]) == "" {
			h.message("Сначала выберите TAA или FSR")
			return
		}
		h.change(func(s *session) { s.toggleGeneration() })
	})
	h.pair(scaling, frameLimit.key, frameLimit.name, 622, 273, 328, func() {
		h.change(func(s *session) { s.nextLimit() })
	})
	h.line(scaling, "scaleHint", "", 327)
	h.line(scaling, "", "Тест FPS всегда измеряет базовую частоту без генерации и лимита.", 357)
	h.sub(scaling, "Готовые настройки", 391)
	h.line(scaling, "", "MSAA 4× при цветных вспышках. Отключает генерацию, объёмный свет, SSR и RT.", 426)
	h.line(scaling, "", "Профиль 60 FPS включает FSR «Качество» и низкие эффекты без генерации.", 454)
	h.btn(scaling, "", "К эффектам", 264, 497, 222, 43, "", func() { h.show(effects) })
	h.btn(scaling, "scale_msaa4", "MSAA 4×", 496, 497, 222, 43, "", func() {
		h.change(func(s *session) { s.useMSAA() })
	})
	h.btn(scaling, "", "Профиль 60 FPS", 728, 497, 222, 43, "accent", func() {
		h.change(func(s *session) { s.portable60() })
	})
}

func (h *hub) refreshScaling() {
	aa := strings.TrimSpace(h.s.settings["display.msaa"])
	for _, m := range scaleModes {
		h.active[h.fields["scale_"+m.value]] = aa == m.value
	}
	h.active[h.fields["scale_msaa4"]] = aa == "4"
	h.active[h.fields["gen"]] = h.s.generating()
	h.put("gen", choose(h.s.generating(), "FSR 3.1", "Выкл."))
	h.put(frameLimit.key, frameLimit.label(fallback(h.s.settings[frameLimit.key], "0")))
	switch {
	case aa == "4":
		h.put("scaleHint", "Выбрано MSAA 4×. Чтобы вернуть объёмный свет и отражения, выберите TAA.")
	case selectedScale(aa) == "":
		h.put("scaleHint", "Метод задан в KJK. Для генерации выберите TAA или один из режимов FSR.")
	case h.s.generating():
		h.put("scaleHint", "Запрошена генерация FSR 3.1. Доступность зависит от видеокарты и драйвера.")
	default:
		h.put("scaleHint", "Выбран режим «"+selectedScale(aa)+"». Генерация может увеличить задержку.")
	}
}
