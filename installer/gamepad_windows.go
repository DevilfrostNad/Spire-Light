package main

import (
	"fmt"
	"math"
	"strconv"
)

// KJK persists all three as fractions. Only the ADS dial goes past 100%.
// Read without normalising the file. The game has finer steps than our shortcuts.
type padDial struct {
	key, title           string
	initial, limit, step int
}

var padDials = []padDial{
	{"pad.sensitivity", "Чувствительность обзора", 50, 100, 5},
	{"pad.deadzone", "Мёртвая зона стиков", 13, 100, 1},
	{"pad.ads_speed", "Обзор при прицеливании", 100, 150, 5},
}

func (d padDial) percent(settings map[string]string) int {
	value, err := strconv.ParseFloat(settings[d.key], 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return d.initial
	}
	return int(math.Round(min(float64(d.limit), max(0, value*100))))
}

func (d padDial) adjust(settings map[string]string, direction int) {
	next := max(0, min(d.limit, d.percent(settings)+direction*d.step))
	// The game's dials match the shortest decimal spellings (1, 0.1, …).
	settings[d.key] = strconv.FormatFloat(float64(next)/100, 'f', -1, 64)
}

type padSwitch struct {
	key, title string
	defaultOn  bool
}

var padSwitches = []padSwitch{
	{"pad.invert", "Инверсия по вертикали", false},
	{"pad.rumble", "Вибрация", true},
	{"pad.aim_assist", "Помощь в прицеливании", true},
	{"pad.toggle_crouch", "Приседание по нажатию", false},
}

func (sw padSwitch) on(settings map[string]string) bool {
	if sw.defaultOn {
		return settings[sw.key] != "false"
	}
	return settings[sw.key] == "true"
}

func padCurve(value string) (title, next string) {
	switch value {
	case "linear":
		return "Линейная", "exponential"
	case "exponential":
		return "Экспоненциальная", "nonlinear"
	default:
		return "Нелинейная", "linear"
	}
}

func padHint(settings map[string]string) string {
	switch settings["input.devices"] {
	case "keys":
		return "В игре выбрана только клавиатура и мышь. Для геймпада включи автовыбор."
	case "pad":
		return "Игра принимает ввод только с геймпада. Автовыбор вернёт и клавиатуру."
	}
	if padDials[1].percent(settings) == 100 {
		return "При мёртвой зоне 100 % стики не реагируют. Уменьши значение."
	}
	if padDials[2].percent(settings) == 0 {
		return "При значении 0 % обзор в прицеле не поворачивается правым стиком."
	}
	return "При дрейфе стика увеличивай мёртвую зону по одному проценту."
}

func (h *hub) gamepadPage() {
	h.head(gamepad, "Геймпад", "Изменения вступят в силу при запуске игры. Назначения кнопок сохранятся.")
	for i, d := range padDials {
		y := 151 + 94*i
		h.txt(gamepad, "", d.title, 264, y, 326, 29, 17, snow, true)
		h.txt(gamepad, d.key, "", 396, y+39, 95, 28, 18, ice, true)
		for _, dir := range []int{-1, 1} {
			x := 264
			if dir > 0 {
				x = 499
			}
			h.btn(gamepad, "", choose(dir > 0, "+", "−"), x, y+32, 91, 40, "", func() {
				h.change(func(s *session) { d.adjust(s.settings, dir) })
			})
		}
	}
	h.btn(gamepad, "pad.curve", "", 606, 157, 344, 43, "", func() {
		h.change(func(s *session) { _, s.settings["pad.curve"] = padCurve(s.settings["pad.curve"]) })
	})
	for i, sw := range padSwitches {
		h.btn(gamepad, sw.key, "", 606, 211+54*i, 344, 43, "", func() {
			h.change(func(s *session) { s.settings[sw.key] = strconv.FormatBool(!sw.on(s.settings)) })
		})
	}
	h.line(gamepad, "padHint", "", 446)
	h.btn(gamepad, "", "К боевой системе", 264, 497, 218, 43, "", func() { h.show(combat) })
	h.btn(gamepad, "padDevice", "", 498, 497, 452, 43, "accent", func() {
		if mode := h.s.settings["input.devices"]; mode == "pad" || mode == "keys" {
			h.change(func(s *session) { s.settings["input.devices"] = "auto" })
		}
	})
}

func (h *hub) refreshGamepad() {
	settings := h.s.settings
	for _, d := range padDials {
		h.put(d.key, fmt.Sprintf("%d %%", d.percent(settings)))
	}
	curve, _ := padCurve(settings["pad.curve"])
	h.put("pad.curve", "Кривая   ·   "+curve)
	for _, sw := range padSwitches {
		on := sw.on(settings)
		h.active[h.fields[sw.key]] = on
		h.put(sw.key, sw.title+"   ·   "+choose(on, "Вкл.", "Выкл."))
	}
	h.put("padHint", padHint(settings))
	mode := settings["input.devices"]
	forced := mode == "keys" || mode == "pad"
	h.put("padDevice", choose(forced, "Включить автовыбор устройства", "Автовыбор устройства включён"))
	var enabled uintptr
	if forced {
		enabled = 1
	}
	enableWin.Call(h.fields["padDevice"], enabled)
}
