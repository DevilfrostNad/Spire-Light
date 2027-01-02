package main

import "spirelight/benchmark"

// These are independent KJK settings. A particle workaround must not
// silently select the Lite preset or change lighting, textures or models.
var effectRows = []graphicOption{
	{"display.effects", "Качество эффектов", []string{"low", "high"}, []string{"Низкое", "Высокое"}},
	{"display.soft_particles", "Мягкие частицы", []string{"false", "true"}, []string{"Выкл.", "Вкл."}},
	{"display.contact_shadows", "Контактные тени", []string{"false", "true"}, []string{"Выкл.", "Вкл."}},
	{"display.ambient_occlusion", "Затенение в углах", []string{"off", "low", "medium", "high"}, []string{"Выкл.", "Низкое", "Среднее", "Высокое"}},
}

// KJK raises the lower bound on indirect light in dark areas. Keep
// lightmap choices, exposure and the user's current value until a click.
var roomFill = graphicOption{"display.dark_room_light", "Свет в тёмных зонах",
	[]string{"0.00", "0.35", "0.70"}, []string{"0 %", "35 %", "70 %"}}

func (s session) roomValue() string {
	v := s.settings[roomFill.key]
	if v == "" || v == "0" || v == "0.0" {
		return "0.00"
	}
	return v
}

func (s *session) cycleRoomLight() {
	s.settings[roomFill.key] = roomFill.next(s.roomValue())
	s.settings["display.preset"] = "custom"
}

// The existing boolean remains the ordinary shadow guard for older profiles.
func (s *session) cycleRoomGuard() {
	switch {
	case !s.p.RoomGuard:
		s.p.RoomGuard, s.p.RoomContrast, s.p.RoomMidtones = true, false, false
	case !s.p.RoomContrast && s.base.Enhanced && s.edgeSupport:
		s.p.RoomContrast, s.p.RoomMidtones = true, false
	case !s.p.RoomMidtones && s.base.Enhanced && s.edgeSupport:
		s.p.RoomMidtones = true
	default:
		s.p.RoomGuard, s.p.RoomContrast, s.p.RoomMidtones = false, false, false
	}
}

func (s session) roomGuardLabel() (string, string) {
	switch {
	case s.p.RoomGuard && s.p.RoomContrast:
		if !s.fillSupported() {
			return "Пауза", "Выберите улучшенное освещение и подсветку 35 % или 70 %."
		}
		if s.p.RoomMidtones {
			return "Полутона", "На тёмных стенах и полу лучше видны детали. Цвет света сохраняется."
		}
		return "Контраст", "Свет на стенах и полу учитывает исходный оттенок и яркость поверхности."
	case s.p.RoomGuard && s.roomValue() == "0.00":
		return "Да", "Для защиты теней выберите подсветку 35 % или 70 % в тёмных зонах."
	case s.p.RoomGuard:
		return "Да", "Защита теней ограничивает подсветку тёмных поверхностей, сохраняя свет на лицах."
	default:
		return "Нет", "Защита сохраняет глубокие тени при подсветке тёмных помещений."
	}
}

func (h *hub) effectsPage() {
	h.head(effects, "Эффекты", "Настройки применяются при следующем запуске игры.")
	for j, row := range effectRows {
		h.pair(effects, row.key, row.name, 264+j%2*358, 142+j/2*44, 328, func() {
			h.change(func(s *session) { s.cycleGraphic(row) })
		})
	}
	h.pair(effects, "blendMode", "Прозрачные слои", 264, 230, 328, func() {
		h.change((*session).cycleBlend)
		h.clearMeasurement()
	})
	h.pair(effects, roomFill.key, roomFill.name, 622, 230, 328, func() {
		h.change(func(s *session) { s.cycleRoomLight() })
		h.clearMeasurement()
	})
	h.pair(effects, "roomGuard", "Беречь глубокие тени", 264, 274, 328, func() {
		h.change((*session).cycleRoomGuard)
		h.clearMeasurement()
	})
	h.btn(effects, "metalFill", "", 622, 274, 328, 40, "", func() {
		if h.s.edgeSupport && h.s.base.Enhanced {
			h.change(func(s *session) { s.p.MetalFill = !s.p.MetalFill })
			h.clearMeasurement()
		}
	})
	h.btn(effects, "softFlashes", "", 264, 318, 328, 40, "", func() {
		if h.s.guardSupport && h.s.base.Enhanced {
			h.change(func(s *session) { s.p.SoftFlashes = !s.p.SoftFlashes })
			h.clearMeasurement()
		}
	})
	h.txt(effects, "flashHint", "", 622, 318, 328, 40, 16, soft, false)
	h.line(effects, "particleStatus", "", 366)
	h.line(effects, "roomGuardHint", "", 392)
	h.line(effects, "metalHint", "", 418)
	h.btn(effects, "smokeCheck", "", 264, 446, 448, 40, "accent", h.checkSmoke)
	h.btn(effects, "", "Свет и вода", 724, 446, 226, 40, "accent", func() { h.show(colour) })
	h.btn(effects, "", "К графике", 264, 497, 190, 43, "", func() { h.show(video) })
	h.btn(effects, "", "Масштаб и кадры", 466, 497, 246, 43, "accent", func() { h.show(scaling) })
	h.btn(effects, "", "Тест в коридоре", 724, 497, 226, 43, "accent", func() {
		h.selectScene(benchmark.EndarSpire)
		h.show(speed)
	})
}

func (s *session) cycleGraphic(row graphicOption) {
	s.settings[row.key] = row.next(s.settings[row.key])
	s.settings["display.preset"] = "custom"
}

func (s session) metalLabel() (string, string) {
	switch {
	case !s.base.Enhanced || !s.edgeSupport:
		return "Недоступно", "Для подсветки металла нужен тестовый движок Spire Light 1.3."
	case !s.p.MetalFill:
		return "Выкл.", "Подсветка металла помогает различить броню и детали дроидов в тени."
	case !s.metalFill():
		return "На паузе", "Для металла нужны улучшенное освещение и свет в тёмных зонах 35 % или 70 %."
	default:
		return "Вкл.", "Свет сверху действует на модели с картой отражений, включая броню и дроидов."
	}
}

func (s session) flashLabel() (string, string) {
	switch {
	case !s.guardSupport || !s.base.Enhanced:
		return "Недоступно", "Нужен новый движок Spire Light."
	case !s.p.SoftFlashes:
		return "Выкл.", "Уменьшает пересвет ярких лучей."
	case !s.enhancedLight():
		return "На паузе", "Включите улучшенное освещение."
	case s.settings["display.msaa"] != "taa":
		return "На паузе", "Выберите TAA в настройках графики."
	case s.p.MergeTransparency:
		return "На паузе", "Разделите прозрачные слои."
	default:
		return "Вкл.", "Влияет и на яркие огни в сцене."
	}
}

func (h *hub) refreshEffects() {
	flash, flashHint := h.s.flashLabel()
	h.put("softFlashes", "Мягкие вспышки   ·   "+flash)
	h.put("flashHint", flashHint)
	f := h.fields["softFlashes"]
	h.active[f] = h.s.softFlashes()
	var allow uintptr
	if !h.busy && h.s.base.Enhanced && h.s.guardSupport {
		allow = 1
	}
	enableWin.Call(f, allow)
	h.put("smokeCheck", "Проверить дым · 1080p · "+choose(h.s.settings["display.msaa"] == "fsr_quality", "FSR «Качество»", "TAA"))
	for _, row := range effectRows {
		h.put(row.key, row.label(h.s.settings[row.key]))
	}
	h.put(roomFill.key, roomFill.label(h.s.roomValue()))
	shadow, shadowHint := h.s.roomGuardLabel()
	h.put("roomGuard", shadow)
	h.put("roomGuardHint", shadowHint)
	status, hint := h.s.metalLabel()
	h.put("metalFill", "Подсветка металла   ·   "+status)
	h.put("metalHint", hint)
	metal := h.fields["metalFill"]
	h.active[metal] = h.s.metalFill()
	var enabled uintptr
	if !h.busy && h.s.edgeSupport && h.s.base.Enhanced {
		enabled = 1
	}
	enableWin.Call(metal, enabled)
	if h.s.guardSupport && h.s.p.GuardTransparency && !h.s.p.MergeTransparency {
		active := h.s.layerGuard()
		h.put("blendMode", choose(active, "С защитой", "На паузе"))
		h.put("particleStatus", choose(active,
			"Защита от цветных вспышек включена. Слои раздельны. Возможна потеря FPS.",
			"Защита на паузе. Нужны улучшенное освещение и TAA или FSR «Качество»."))
		return
	}
	h.put("blendMode", choose(h.s.p.MergeTransparency, "Вместе", "Раздельно"))
	h.put("particleStatus", choose(h.s.p.MergeTransparency,
		"Включено объединение слоёв KJK. При зелёных блоках выберите «Раздельно».",
		"Слои идут в исходном порядке. Разрешение частиц задаёт качество эффектов."))
}
