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

func (h *hub) effectsPage() {
	h.head(effects, "Эффекты", "Настройки применяются при следующем запуске. Выбор пресета сбрасывает их.")
	for j, row := range effectRows {
		h.pair(effects, row.key, row.name, 264+j%2*358, 158+j/2*53, 328, func() {
			h.change(func(s *session) { s.cycleGraphic(row) })
		})
	}
	h.sub(effects, "Зелёные блоки в дыму на «Эндар Спайр»", 280)
	h.line(effects, "", "Попробуйте низкое качество эффектов. Оно снижает разрешение частиц.", 322)
	h.line(effects, "", "Мягкие частицы можно оставить включёнными. Тени и отражения сохранятся.", 352)
	h.line(effects, "particleStatus", "", 396)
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

func (h *hub) refreshEffects() {
	for _, row := range effectRows {
		h.put(row.key, row.label(h.s.settings[row.key]))
	}
	h.put("particleStatus", choose(h.s.settings["display.effects"] == "low",
		"Сейчас выбрано низкое качество эффектов.",
		"Сравните один и тот же ракурс до и после изменения."))
}
