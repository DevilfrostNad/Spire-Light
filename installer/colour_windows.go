package main

import "strings"

// Values map directly to KJK 0.26.1's graphics menu. Read defaults without
// populating absent keys or rewriting values selected in the game.
type lightOption struct {
	graphicOption
	initial string
}

func strengthOption(key, name string) lightOption {
	return lightOption{graphicOption{key, name,
		[]string{"0.25", "0.50", "0.75", "1.00", "1.25", "1.50"},
		[]string{"25 %", "50 %", "75 %", "100 %", "125 %", "150 %"}}, "1.00"}
}

var colourRows = []lightOption{
	{graphicOption{"display.water", "Вода", []string{"classic", "enhanced"}, []string{"Классика", "Улучш."}}, "enhanced"},
	strengthOption("display.ssr_strength", "Сила отражений"),
	{graphicOption{"display.volumetrics_strength", "Объёмный свет", []string{"0.25", "0.50", "0.75", "1.00", "1.25", "1.50", "2.00"}, []string{"25 %", "50 %", "75 %", "100 %", "125 %", "150 %", "200 %"}}, "1.00"},
	{graphicOption{"display.bloom", "Свечение", []string{"0.00", "0.25", "0.50", "0.75", "1.00", "1.25", "1.50", "2.00"}, []string{"Выкл.", "25 %", "50 %", "75 %", "100 %", "125 %", "150 %", "200 %"}}, "1.00"},
	{graphicOption{"display.exposure_bias", "Экспозиция", []string{"-1.0", "-0.6", "-0.3", "0.0", "0.3", "0.6", "1.0"}, []string{"−1 EV", "−0,6 EV", "−0,3 EV", "0 EV", "+0,3 EV", "+0,6 EV", "+1 EV"}}, "0.0"},
	{graphicOption{"display.tonemap", "Цветопередача", []string{"agx", "agx_punchy", "aces", "rolloff", "off"}, []string{"AgX", "AgX яркий", "ACES", "Rolloff", "Выкл."}}, "agx"},
}

const (
	aoStrength  = "display.ao_strength"
	pbrSpecular = "display.pbr_specular"
)

var surfaceRows = []lightOption{
	strengthOption(aoStrength, "Сила затенения"),
	strengthOption(pbrSpecular, "Блики материалов"),
}

var rayRows = []lightOption{
	{graphicOption{"display.rt_direct", "Прямой свет", []string{"off", "auto", "all"}, []string{"Выкл.", "Авто", "Все"}}, "off"},
	{graphicOption{"display.rt_reflections", "Отражения RT", []string{"false", "true"}, []string{"Выкл.", "Вкл."}}, "false"},
	{graphicOption{"display.rt_gi", "Непрямой свет RT", []string{"false", "true"}, []string{"Выкл.", "Вкл."}}, "false"},
	strengthOption("display.rt_gi_strength", "Сила непрямого света"),
}

// Only AO needs temporal AA. KJK also accepts older boolean spellings for
// both effects and defaults to PBR on and AO off when their keys are absent.
func (s session) surfacePause(key string) string {
	if key != aoStrength && key != pbrSpecular {
		return ""
	}
	if !s.base.Enhanced {
		return "Для затенения и бликов нужен новый движок Spire Light."
	}
	if !s.enhancedLight() {
		return "Для затенения и бликов выберите Enhanced или Enhanced Lightmaps."
	}
	if key == pbrSpecular {
		switch strings.ToLower(strings.TrimSpace(s.settings["display.pbr"])) {
		case "false", "off", "0":
			return "Для бликов включите PBR."
		}
		return ""
	}
	temporal := selectedScale(s.settings["display.msaa"]) != ""
	switch strings.ToLower(strings.TrimSpace(s.settings["display.ambient_occlusion"])) {
	case "low", "medium", "high", "on", "1", "true":
		if !temporal {
			return "Для затенения выберите TAA или FSR."
		}
		return ""
	}
	if !temporal {
		return "Включите «Затенение в углах» и выберите TAA или FSR."
	}
	return "Включите «Затенение в углах» в разделе «Эффекты»."
}

func (s session) surfaceHint() string {
	ao, spec := s.surfacePause(aoStrength), s.surfacePause(pbrSpecular)
	if ao == spec {
		return fallback(ao, "Сброс цвета сохраняет выбранную силу затенения и бликов.")
	}
	return strings.TrimSpace(ao + " " + spec)
}

func (s session) lightValue(row lightOption) string {
	return fallback(s.settings[row.key], row.initial)
}

func (s *session) cycleLight(row lightOption) {
	if s.surfacePause(row.key) != "" {
		return
	}
	s.settings[row.key] = row.next(s.lightValue(row))
	s.settings["display.preset"] = "custom"
}

func (h *hub) lightPairs(page, y, step int, rows []lightOption) {
	for n, row := range rows {
		h.pair(page, row.key, row.name, 264+n%2*358, y+n/2*step, 328, func() {
			h.change(func(s *session) { s.cycleLight(row) })
		})
	}
}

func (h *hub) colourPage() {
	h.head(colour, "Свет и вода", "")
	h.line(colour, "colourHint", "", 111)
	h.btn(colour, "whitecaps", "", 480, 57, 207, 40, "", func() {
		if h.s.base.Enhanced && h.s.edgeSupport {
			h.change(func(s *session) { s.p.Whitecaps = !s.p.Whitecaps })
		}
	})
	h.btn(colour, "shadowDetail", "", 697, 57, 253, 40, "", func() {
		if h.s.shadowSupport && h.s.base.Enhanced {
			h.change(func(s *session) { s.p.ShadowDetail = !s.p.ShadowDetail })
		}
	})
	const top, step = 142, 44
	h.lightPairs(colour, top, step, colourRows)
	h.lightPairs(colour, top+3*step, step, surfaceRows)
	h.btn(colour, "deepWater", "", 264, top+4*step, 328, 40, "", func() {
		if h.s.edgeSupport {
			h.change(func(s *session) { s.p.WaterGuard = !s.p.WaterGuard })
		}
	})
	h.btn(colour, "mapSeams", "", 622, top+4*step, 328, 40, "", func() {
		h.change(func(s *session) { s.p.LightmapGuard = !s.p.LightmapGuard })
	})
	h.pair(colour, "edgeSSR", "Отражения", 264, top+5*step, 328, func() {
		if h.s.edgeSupport {
			h.change(func(s *session) { s.p.Edges.SSR = !s.p.Edges.SSR })
		}
	})
	h.pair(colour, "edgeContact", "Контактные тени", 622, top+5*step, 328, func() {
		if h.s.edgeSupport {
			h.change(func(s *session) { s.p.Edges.Contact = !s.p.Edges.Contact })
		}
	})
	h.line(colour, "surfaceHint", "", 408)
	h.line(colour, "edgeHint", "", 435)
	h.line(colour, "depthHint", "", 462)
	h.btn(colour, "", "К эффектам", 264, 497, 210, 43, "", func() { h.show(effects) })
	h.btn(colour, "", "Сбросить цвет", 486, 497, 212, 43, "", func() {
		h.change(func(s *session) { s.resetColour() })
	})
	h.btn(colour, "", "Трассировка лучей", 710, 497, 240, 43, "accent", func() { h.show(rays) })
}

// Leave the water, lighting, reflection and shadow settings intact.
func (s *session) resetColour() {
	for _, row := range colourRows {
		switch row.key {
		case "display.exposure_bias", "display.tonemap", "display.bloom":
			s.settings[row.key] = row.initial
		}
	}
	s.settings["display.preset"] = "custom"
}

func (h *hub) rayPage() {
	h.head(rays, "Трассировка лучей", "Требуются поддержка GPU, улучшенное освещение, TAA или FSR и тени «Ультра».")
	h.btn(rays, "rayOn", "Тени · Ультра", 264, 158, 328, 43, "accent", func() {
		if !h.s.canEnableRays() {
			h.message("Выберите улучшенное освещение и TAA или FSR")
			return
		}
		h.change(func(s *session) { s.setUltra(true) })
	})
	h.btn(rays, "rayOff", "Тени · Высокие", 622, 158, 328, 43, "", func() {
		h.change(func(s *session) { s.setUltra(false) })
	})
	h.lightPairs(rays, 226, 53, rayRows)
	h.sub(rays, "Проверка работы", 344)
	h.line(rays, "rayHint", "", 383)
	h.line(rays, "raySSR", "", 411)
	h.line(rays, "", "Сравнение на Манаане запустит 4 теста с TAA и тенями «Ультра» без записи настроек.", 439)
	h.btn(rays, "", "К свету и воде", 264, 497, 211, 43, "", func() { h.show(colour) })
	h.btn(rays, "", "Сравнить отражения RT", 487, 497, 269, 43, "accent", h.measureReflections)
	h.btn(rays, "", "Тест FPS", 768, 497, 182, 43, "", func() { h.show(speed) })
}

func reflectionHint(ssr string) string {
	switch ssr {
	case "half":
		return "Для игры выбраны экранные отражения в половинном разрешении."
	case "full":
		return "Для игры выбраны экранные отражения в полном разрешении."
	default:
		return "Для отражений RT включите отражения в разделе «Графика»."
	}
}

func (s session) canEnableRays() bool {
	mode := s.settings["display.lighting"]
	return (mode == "enhanced" || mode == "baked") && selectedScale(s.settings["display.msaa"]) != ""
}

func (s *session) setUltra(on bool) {
	if on && !s.canEnableRays() {
		return
	}
	s.settings["display.shadows"] = choose(on, "ultra", "high")
	s.settings["display.preset"] = "custom"
}

func (s session) shadowLabel() (string, string) {
	switch {
	case !s.shadowSupport || !s.base.Enhanced:
		return "Недоступно", "Для деталей теней нужен движок Spire Light dev.17."
	case !s.p.ShadowDetail:
		return "Выкл.", "Сила отражений и объёмного света действует при включённых эффектах."
	case !s.enhancedLight():
		return "На паузе", "Для деталей теней включите улучшенное освещение."
	case !s.shadowDetail():
		return "На паузе", "Для деталей теней выберите обычный AgX в строке «Цветопередача»."
	default:
		return "Вкл.", "В тени лучше видна фактура поверхностей. Яркие области сохраняют свой цвет."
	}
}

func (h *hub) refreshColour() {
	shadow, colourHint := h.s.shadowLabel()
	h.put("shadowDetail", "Детали теней   ·   "+shadow)
	h.put("colourHint", colourHint)
	detail := h.fields["shadowDetail"]
	h.active[detail] = h.s.shadowDetail()
	var allow uintptr
	if !h.busy && h.s.shadowSupport && h.s.base.Enhanced {
		allow = 1
	}
	enableWin.Call(detail, allow)
	for _, rows := range [][]lightOption{colourRows, rayRows} {
		for _, row := range rows {
			h.put(row.key, row.label(h.s.lightValue(row)))
		}
	}
	for _, row := range surfaceRows {
		paused := h.s.surfacePause(row.key) != ""
		h.put(row.key, choose(paused, "На паузе", row.label(h.s.lightValue(row))))
		var enabled uintptr
		if !h.busy && !paused {
			enabled = 1
		}
		enableWin.Call(h.fields[row.key], enabled)
	}
	h.put("surfaceHint", h.s.surfaceHint())
	guard := h.s.p.LightmapGuard
	h.put("mapSeams", "Защита стыков   ·   "+choose(guard, "Вкл.", "Выкл."))
	h.active[h.fields["mapSeams"]] = guard
	edges := h.s.edgeFilters()
	var enabled uintptr
	if h.s.edgeSupport && !h.busy {
		enabled = 1
	}
	for key, on := range map[string]bool{"edgeSSR": edges.SSR, "edgeContact": edges.Contact} {
		b := h.fields[key]
		h.active[b] = on
		h.put(key, choose(h.s.edgeSupport, choose(on, "Вкл.", "Выкл."), "Недоступно"))
		enableWin.Call(b, enabled)
	}
	h.put("edgeHint", choose(h.s.edgeSupport, "Экспериментальные фильтры. Защита стыков сглаживает перепады света.", "Для фильтров воды, теней и отражений нужен новый движок Spire Light."))
	water := h.fields["deepWater"]
	shaders := h.s.shaders()
	crests := h.fields["whitecaps"]
	h.active[crests] = shaders.Whitecaps
	foam := "Выкл."
	switch {
	case !h.s.edgeSupport || !h.s.base.Enhanced:
		foam = "Недоступно"
	case shaders.Whitecaps:
		foam = "Вкл."
		h.put("edgeHint", "Пена на гребнях волн в открытом море. У берега действует обычный прибой.")
	case h.s.p.Whitecaps:
		foam = "На паузе"
		h.put("edgeHint", "Для пены выберите улучшенные воду и свет, TAA, FSR или отключите MSAA.")
	}
	h.put("whitecaps", "Пена волн   ·   "+foam)
	enableWin.Call(crests, enabled)
	active := shaders.Water
	h.active[water] = active
	label := choose(active, "Вкл.", "Выкл.")
	hint := "Фильтр глубины уменьшает просвечивание пены под поверхностью воды."
	if !h.s.edgeSupport {
		label = "Недоступно"
		hint = ""
	} else if aa := h.s.settings["display.msaa"]; (aa == "2" || aa == "4") && (!h.s.p.WaterGuard || active) {
		hint = "При MSAA фильтр включает расчёт глубины во всех сценах. Возможна потеря FPS."
	} else if h.s.p.WaterGuard && !active {
		label = "На паузе"
		hint = "Выберите улучшенные воду и свет, затем TAA, FSR или MSAA 2× либо 4×."
	}
	h.put("deepWater", "Глубокая вода   ·   "+label)
	h.put("depthHint", hint)
	enableWin.Call(water, enabled)
	h.put("raySSR", reflectionHint(h.s.settings["display.ssr"]))
	shadows := h.s.settings["display.shadows"]
	h.active[h.fields["rayOn"]] = shadows == "ultra"
	h.active[h.fields["rayOff"]] = shadows == "high"
	if shadows == "ultra" {
		h.put("display.shadows", "Ультра")
	}
	switch {
	case shadows != "ultra":
		h.put("rayHint", "Настройки лучей сохраняются. Чтобы задействовать их, выберите «Ультра».")
	case !h.s.canEnableRays():
		h.put("rayHint", "Проверьте освещение и сглаживание. Для проверки выберите TAA или FSR.")
	default:
		h.put("rayHint", "Выбрано «Ультра». Проверьте статус трассировки в отчёте теста FPS.")
	}
}
