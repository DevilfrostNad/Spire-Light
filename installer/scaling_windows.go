package main

import (
	"strconv"
	"strings"
)

// Match KJK TextScale::PERCENTS. This setting changes menu and dialogue
// text together and is independent of the render resolution and presets.
const textScaleKey = "display.text_scale"

func (s session) textPercent() int {
	value, err := strconv.Atoi(s.settings[textScaleKey])
	if err == nil && value >= 80 && value <= 150 && value%10 == 0 && strconv.Itoa(value) == s.settings[textScaleKey] {
		return value
	}
	return 100
}

func (s *session) changeText(step int) {
	switch step {
	case -1, 1:
		s.settings[textScaleKey] = strconv.Itoa(min(150, max(80, s.textPercent()+step*10)))
	case 0:
		s.settings[textScaleKey] = "100"
	}
}

func (h *hub) textControls() {
	h.txt(scaling, "", "Текст меню и диалогов", 264, 380, 192, 40, 16, snow, false)
	for _, button := range []struct {
		key, caption   string
		x, width, step int
	}{
		{"textDown", "−", 460, 48, -1},
		{"textReset", "", 516, 96, 0},
		{"textUp", "+", 620, 48, 1},
	} {
		h.btn(scaling, button.key, button.caption, button.x, 380, button.width, 40, "", func() {
			h.change(func(s *session) { s.changeText(button.step) })
		})
	}
	h.txt(scaling, "textHint", "", 682, 380, 268, 40, 15, soft, false)
}

func (h *hub) refreshText() {
	pct := h.s.textPercent()
	h.put("textReset", strconv.Itoa(pct)+" %")
	h.put("textHint", choose(pct > 100, "Текст обрезан? Нажмите на число.", "Нажмите на число для сброса."))
	for key, available := range map[string]bool{"textDown": pct > 80, "textUp": pct < 150} {
		var enabled uintptr
		if available && !h.busy {
			enabled = 1
		}
		enableWin.Call(h.fields[key], enabled)
	}
}

var frameLimit = graphicOption{"display.frame_limit", "Лимит FPS", []string{"0", "30", "40", "60", "90", "120", "144"}, []string{"Выкл.", "30", "40", "60", "90", "120", "144"}}

func (s *session) setScale(aa string) {
	if selectedScale(aa) == "" {
		return
	}
	s.settings["display.msaa"] = aa
	s.settings["display.preset"] = "custom"
}

// MSAA uses a different transparency path. Keep values for single-sample
// effects intact so selecting native TAA can use them again.
func (s *session) useMSAA(samples string) {
	if samples != "2" && samples != "4" {
		return
	}
	s.settings["display.msaa"] = samples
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
	h.headWidth(scaling, "Масштаб и кадры", "", 402)
	h.btn(scaling, "compareGeneration", "Сравнить генерацию", 675, 57, 275, 42, "accent", h.compareGeneration)
	h.btn(scaling, "resolution", "", 264, 107, 328, 38, "accent", h.chooseResolution)
	h.txt(scaling, "", "FSR меняет внутренний масштаб кадра.", 608, 107, 342, 38, 15, soft, false)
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
	h.line(scaling, "", "«Сравнить генерацию» запустит одну сцену в окне дважды без лимита FPS.", 352)
	h.textControls()
	h.line(scaling, "", "MSAA 2× и 4× отключают генерацию кадров, объёмный свет, SSR и RT.", 426)
	h.line(scaling, "", "Профиль 60 FPS включает FSR «Качество» и низкие эффекты без генерации.", 454)
	h.btn(scaling, "", "К эффектам", 264, 497, 222, 43, "", func() { h.show(effects) })
	for i, samples := range []string{"2", "4"} {
		h.btn(scaling, "scale_msaa"+samples, "MSAA "+samples+"×", 496+i*116, 497, 106, 43, "", func() {
			h.change(func(s *session) { s.useMSAA(samples) })
		})
	}
	h.btn(scaling, "", "Профиль 60 FPS", 728, 497, 222, 43, "accent", func() {
		h.change(func(s *session) { s.portable60() })
	})
}

func (h *hub) refreshScaling() {
	h.put("resolution", "Разрешение  ·  "+h.s.resolution().label(displayPixels{})+"  ▾")
	h.refreshText()
	aa := strings.TrimSpace(h.s.settings["display.msaa"])
	for _, m := range scaleModes {
		h.active[h.fields["scale_"+m.value]] = aa == m.value
	}
	h.active[h.fields["scale_msaa2"]] = aa == "2"
	h.active[h.fields["scale_msaa4"]] = aa == "4"
	h.active[h.fields["gen"]] = h.s.generating()
	h.put("gen", choose(h.s.generating(), "FSR 3.1", "Выкл."))
	h.put(frameLimit.key, frameLimit.label(fallback(h.s.settings[frameLimit.key], "0")))
	switch {
	case aa == "2" || aa == "4":
		h.put("scaleHint", "Выбрано MSAA "+aa+"×. Чтобы вернуть объёмный свет и отражения, выберите TAA.")
	case selectedScale(aa) == "":
		h.put("scaleHint", "Метод задан в KJK. Для генерации выберите TAA или один из режимов FSR.")
	case h.s.generating():
		h.put("scaleHint", "Запрошена генерация FSR 3.1. Доступность зависит от видеокарты и драйвера.")
	default:
		h.put("scaleHint", "Выбран режим «"+selectedScale(aa)+"». Генерация может увеличить задержку.")
	}
}
