package main

import (
	"context"
	"fmt"
	"maps"
	"path/filepath"
	"strings"
	"time"

	"spirelight/benchmark"
	"spirelight/desktop"
	"spirelight/discover"
	"spirelight/lighting"
)

type graphicOption struct {
	key, name      string
	values, labels []string
}

var graphicRows = []graphicOption{
	{"display.shadows", "Тени", []string{"off", "low", "high"}, []string{"Выкл.", "Низкие", "Высокие"}},
	{"display.ssr", "Отражения", []string{"off", "half", "full"}, []string{"Выкл.", "½", "Полные"}},
	{"display.volumetrics", "Объёмный свет", []string{"off", "low", "high"}, []string{"Выкл.", "Низкий", "Высокий"}},
	{"display.cloth", "Физика ткани", []string{"off", "low", "medium", "high"}, []string{"Выкл.", "Низкая", "Средняя", "Высокая"}},
}

func (r graphicOption) label(value string) string {
	for j, v := range r.values {
		if value == v {
			return r.labels[j]
		}
	}
	return "По игре"
}
func (r graphicOption) next(value string) string {
	for j, v := range r.values {
		if value == v {
			return r.values[(j+1)%len(r.values)]
		}
	}
	return r.values[0]
}
func (h *hub) pair(p int, key, title string, x, y, w int, fn func()) {
	h.txt(p, "", title, x, y, w-118, 40, 16, snow, false)
	h.btn(p, key, "", x+w-112, y, 112, 40, "", fn)
}
func (h *hub) toggleK1Light() {
	if h.s.p.BeforeK1Light != nil {
		if alert(h.hwnd, "Вернуть прежний свет K1? Позднейшие ручные отключения подсветки сохранятся. Остальные настройки графики и моды не изменятся.", 0x124) {
			h.change((*session).restoreK1Light)
			h.clearMeasurement()
		}
		return
	}
	if !h.s.supportsK1Light() {
		return
	}
	level := "35 %"
	if h.s.settings["display.dark_room_light"] == "0.70" {
		level = "70 %"
	}
	if alert(h.hwnd, "Включить улучшенное освещение, PBR, материалы лиц, подсветку кожи и волос, контраст помещений и защиту стыков?\n\nПодсветка в тени — "+level+". Установленные карты освещения останутся активны. Прежние значения можно вернуть здесь.", 0x124) {
		h.change((*session).enableK1Light)
		h.clearMeasurement()
	}
}

func (h *hub) refreshK1Light() {
	restore := h.s.p.BeforeK1Light != nil
	h.put("k1Light", choose(restore, "Вернуть прежний свет", "Включить свет K1"))
	var enabled uintptr
	if !h.busy && (restore || h.s.supportsK1Light()) {
		enabled = 1
	}
	enableWin.Call(h.fields["k1Light"], enabled)
}

func (h *hub) videoPage() {
	h.head(video, "Графика", "")
	h.txt(video, "", "Выберите качество или настройте эффекты по отдельности.", 264, 111, 455, 27, 16, soft, false)
	h.btn(video, "k1Light", "", 732, 106, 218, 37, "accent", h.toggleK1Light)
	for j, key := range []string{"lite", "balanced", "high"} {
		h.btn(video, key, []string{"Лёгкая", "Сбалансированная", "Высокая"}[j], 264+j*234, 156, 218, 49, "", func() {
			h.change(func(s *session) {
				s.p.Preset = key
				for k, v := range discover.Settings(key) {
					if k == "display.lighting" && s.settings[k] == "baked" {
						continue
					}
					s.settings[k] = v
				}
			})
		})
	}
	for j, r := range graphicRows {
		h.pair(video, r.key, r.name, 264+j%2*358, 222+j/2*53, 328, func() {
			h.change(func(s *session) { s.cycleGraphic(r) })
		})
	}
	h.pair(video, "pbr", "Материалы PBR", 264, 328, 328, func() {
		h.change(func(s *session) { s.setPBR(s.settings["display.pbr"] != "true") })
	})
	h.pair(video, "grass", "Трава", 622, 328, 328, func() {
		h.change(func(s *session) {
			s.settings["display.grass"] = choose(s.settings["display.grass"] == "true", "false", "true")
			s.settings["display.preset"] = "custom"
		})
	})
	h.pair(video, "mesh", "Сглаживание моделей", 264, 381, 328, func() {
		if !h.s.base.Enhanced {
			h.message("Нужна сборка движка Spire Light")
			return
		}
		if h.s.p.Detail.People {
			h.message("Сначала отключите детализацию персонажей")
			return
		}
		h.change(func(s *session) { s.p.Geometry = !s.p.Geometry })
	})
	h.pair(video, "skin", "Кожа, глаза и волосы", 622, 381, 328, h.togglePortraits)
	h.btn(video, "faceFill", "", 699, 430, 251, 30, "", func() {
		if h.s.base.Enhanced && h.s.edgeSupport {
			h.change(func(s *session) { s.p.FaceFill = !s.p.FaceFill })
			h.clearMeasurement()
		}
	})
	h.btn(video, "hairFill", "", 699, 463, 251, 30, "", func() {
		if h.s.base.Enhanced && h.s.edgeSupport {
			h.change(func(s *session) { s.p.HairFill = !s.p.HairFill })
			h.clearMeasurement()
		}
	})
	h.txt(video, "portraitHint", "", 264, 435, 426, 25, 15, ice, false)
	h.txt(video, "detailHint", "", 264, 460, 426, 25, 15, soft, false)
	h.btn(video, "", "Детализация моделей", 264, 497, 191, 43, "accent", func() { h.show(detail) })
	h.btn(video, "", "Эффекты", 464, 497, 98, 43, "accent", func() { h.show(effects) })
	h.btn(video, "", "Движение", 571, 497, 103, 43, "accent", func() { h.show(movement) })
	h.btn(video, "", "Фоторежим", 683, 497, 119, 43, "accent", func() { h.show(photos) })
	h.btn(video, "", "К сравнению", 811, 497, 139, 43, "accent", func() { h.show(portraits) })
}

func (h *hub) togglePortraits() {
	if !h.s.base.Enhanced {
		h.message("Нужен движок Spire Light с поддержкой материалов")
		return
	}
	enable := !h.s.p.Portraits
	if enable && !h.s.canUsePortraits() && !alert(h.hwnd, "Для режима «Кожа, глаза и волосы» нужны материалы PBR и улучшенное освещение. Включить недостающие параметры вместе с режимом?", 0x124) {
		return
	}
	h.change(func(s *session) { s.setPortraits(enable) })
}

func (s session) faceLabel() (string, string) {
	switch {
	case !s.base.Enhanced || !s.edgeSupport:
		return "Недоступно", ""
	case !s.p.FaceFill:
		return "Выкл.", ""
	case !s.p.Portraits || !s.canUsePortraits():
		return "На паузе", "Включите «Кожа, глаза и волосы» для подсветки лиц."
	case !s.fillSupported():
		return "На паузе", "В «Эффектах» задайте свет в тёмных зонах 35 % или 70 %."
	default:
		return "Вкл.", "В тени чуть светлее кожа и глаза без масок."
	}
}

func (h *hub) refreshMaterials() {
	h.refreshK1Light()
	on := h.s.effective().portraits
	h.active[h.fields["skin"]] = on
	h.put("skin", choose(on, "Вкл.", "Выкл."))
	hint := "Сравните материалы на Траске без замены моделей."
	switch {
	case !h.s.base.Enhanced:
		hint = "Для новых материалов нужен движок Spire Light."
	case !h.s.canUsePortraits():
		hint = "Для этих материалов нужны PBR и свет Enhanced."
	case on:
		hint = "Режим активен. Отключение PBR также выключит его."
	}
	status, faceHint := h.s.faceLabel()
	if faceHint != "" {
		hint = faceHint
	}
	hairStatus := choose(h.s.p.HairFill, choose(h.s.hairFill(), "Вкл.", "На паузе"), "Выкл.")
	if !h.s.base.Enhanced || !h.s.edgeSupport {
		hairStatus = "Недоступно"
	} else if h.s.p.HairFill && !h.s.hairFill() {
		hint = "Для волос нужны материалы и свет в тени 35 % или 70 %."
	} else if h.s.hairFill() {
		hint = "Свет на волосах действует на отдельные пряди."
	}
	h.put("hairFill", "Свет на волосах  ·  "+hairStatus)
	h.active[h.fields["hairFill"]] = h.s.hairFill()
	h.put("portraitHint", hint)
	h.put("faceFill", "Свет на лицах  ·  "+status)
	face := h.fields["faceFill"]
	h.active[face] = h.s.faceFill()
	var enabled uintptr
	if !h.busy && h.s.base.Enhanced && h.s.edgeSupport {
		enabled = 1
	}
	enableWin.Call(face, enabled)
	enableWin.Call(h.fields["hairFill"], enabled)
}
func (h *hub) combatPage() {
	h.headWidth(combat, "Боевая система", "Для классического боя достаточно обеих игр KOTOR.", 450)
	h.btn(combat, "", "Геймпад", 732, 57, 218, 43, "accent", func() { h.show(gamepad) })
	h.btn(combat, classic, "Classic KOTOR", 264, 167, 326, 52, "", func() {
		h.change(func(s *session) { s.settings["game.combat_mode"] = classic })
	})
	h.btn(combat, "ja", "Jedi Academy", 606, 167, 344, 52, "", func() { h.setAcademy("", true) })
	h.txt(combat, "", "Тактическая пауза и очередь действий", 264, 229, 328, 25, 15, soft, false)
	h.txt(combat, "", "Бой в реальном времени", 606, 229, 340, 25, 15, soft, false)
	h.txt(combat, "", "Папка Jedi Academy", 264, 276, 326, 42, 18, snow, true)
	h.btn(combat, "jaCheck", "Проверить", 606, 276, 139, 42, "", func() { h.setAcademy("", false) })
	h.btn(combat, "", "Выбрать папку…", 757, 276, 193, 42, "accent", func() {
		if dir := desktop.Folder(h.hwnd, "Папка Jedi Academy или GameData"); dir != "" {
			h.setAcademy(dir, false)
		}
	})
	h.txt(combat, "jaFolder", "", 264, 327, 686, 27, 15, soft, false)
	h.txt(combat, "jaStatus", "Нажмите «Проверить», чтобы найти игру в указанной папке, Steam или GOG.", 264, 357, 686, 29, 15, ice, false)
	h.pair(combat, "mouse", "Современное управление WASD в классическом режиме", 264, 404, 686, func() {
		h.change(func(s *session) {
			s.settings["game.controls_preset"] = choose(s.settings["game.controls_preset"] == "modern", "classic", "modern")
		})
	})
	h.line(combat, "combatHint", "", 461)
	h.line(combat, "", "В Classic выбери ячейку руки в экипировке, затем оружие и нажми OK.", 489)
	h.line(combat, "", "В Jedi Academy и Advanced кнопка Switch Weapons меняет комплекты.", 517)
}

func (h *hub) setAcademy(dir string, enable bool) {
	checkOnly := dir == "" && !enable
	if checkOnly {
		if err := h.s.ready(); err != nil {
			h.put("jaStatus", err.Error())
			return
		}
	}
	h.put("jaStatus", "Проверяем файлы Jedi Academy…")
	h.work("Ищем Jedi Academy…", false, func(ctx context.Context, s session, _ func(int, string)) (func(), error) {
		ctx, stop := context.WithTimeout(ctx, 40*time.Second)
		defer stop()
		var path string
		var err error
		if dir == "" {
			path, err = s.findAcademy(ctx)
		} else {
			path, err = s.academy(ctx, dir)
		}
		// h.work cloned the settings. Save the verified installation before
		// displaying it, without switching combat on a simple folder check.
		if err == nil && (enable || path != s.settings["install.ja"]) {
			s.selectAcademy(path, enable)
			err = s.store("")
		}
		return func() {
			if err != nil {
				status := err.Error()
				if path != "" {
					status = "Игра найдена, но сохранить настройки не удалось."
				}
				h.put("jaStatus", status)
				if checkOnly {
					h.message("Проверка Jedi Academy завершена")
				} else {
					h.fail(err)
				}
				return
			}
			h.s.settings = s.settings
			h.refresh()
			h.put("jaStatus", "KJK распознал файлы Jedi Academy. Бой в реальном времени доступен.")
			h.message(choose(enable, "Включён режим Jedi Academy", "Папка проверена. Режим боя не изменён."))
		}, nil
	})
}

func (h *hub) languagePage() {
	h.head(localize, "Русификаторы", "KotOR Russian Project   /   Mechanics VoiceOver    ·    Текст и звук")
	h.btn(localize, "", "Скачать перевод", 264, 157, 205, 44, "accent", func() { h.show(downloads) })
	h.btn(localize, "", "Папка с переводом…", 481, 157, 241, 44, "", func() {
		if dir := desktop.Folder(h.hwnd, "Папка KOTOR I с установленным переводом"); dir != "" {
			h.checkLanguage(dir, false)
		}
	})
	h.btn(localize, "", "Проверить файлы", 734, 157, 216, 44, "", func() { h.checkLanguage(fallback(h.s.p.RussianK1, h.s.base.K1), false) })
	h.line(localize, "langPath", "", 222)
	h.line(localize, "langInfo", "Язык озвучки и роликов нужно проверить в игре.", 252)
	h.btn(localize, "original", "Основная папка KOTOR I", 264, 302, 334, 46, "", func() { h.change(func(s *session) { s.p.K1R = false; s.p.Russian = false }) })
	h.btn(localize, "russian", "Папка с переводом", 610, 302, 340, 46, "", func() { h.checkLanguage(fallback(h.s.p.RussianK1, h.s.base.K1), true) })
	h.pair(localize, "override", "Подключить Override перевода, включая другие замены", 264, 368, 686, func() { h.change(func(s *session) { s.p.UseOverride = !s.p.UseOverride }) })
	h.line(localize, "fontHint", languageFolderHelp, 434)
	h.line(localize, "", "Если вместо русских букв видны другие знаки, проверь шрифты перевода.", 461)
	h.line(localize, "", "Лаунчер не запускает сторонние установщики. Меню KJK может быть на английском.", 502)
}
func (h *hub) checkLanguage(path string, activate bool) {
	h.work("Проверяем текст, звук и ролики…", false, func(ctx context.Context, s session, _ func(int, string)) (func(), error) {
		if overlap(path, s.p.K1RPath) {
			return nil, fmt.Errorf("Для перевода и K1R нужны разные копии игры.")
		}
		info, err := localization(path, s.base.K2)
		if err != nil {
			return nil, err
		}
		return func() {
			if !info.Cyrillic {
				if !alert(h.hwnd, "Русский текст Windows-1251 не распознан. Если это отдельная озвучка, можно продолжить. Подключить эту папку?", 0x124) {
					h.message("Выбор папки не изменён")
					return
				}
			}
			h.change(func(next *session) {
				if !strings.EqualFold(path, next.p.RussianK1) {
					next.p.Confirmed = ""
					next.p.ConfirmedTLK = ""
					next.p.UseOverride = false
				}
				next.p.RussianK1 = path
				if activate {
					next.p.K1R = false
					next.p.Russian = true
				}
			})
			if !strings.EqualFold(path, h.s.p.RussianK1) {
				return
			}
			h.put("langInfo", info.summary())
			h.put("fontHint", info.fontHint())
			if h.s.p.K1R || !h.s.p.Russian {
				h.message("Для запуска выберите «Папка с переводом»")
			}
		}, nil
	})
}

func (h *hub) lightPage() {
	h.head(lights, "Освещение", "Дополнительные карты Enhanced Lightmaps для совместимых локаций KOTOR I.")
	h.btn(lights, "standardLight", "Enhanced", 264, 164, 330, 46, "", func() { h.change(func(s *session) { s.settings["display.lighting"] = "enhanced" }) })
	h.btn(lights, "mapsLight", "Enhanced Lightmaps", 606, 164, 344, 46, "", func() { h.doLight("enable", "") })
	h.line(lights, "lightInfo", "Нажмите «Проверить», чтобы узнать состояние общего кэша KJK.", 233)
	h.btn(lights, "", "Проверить", 264, 277, 148, 45, "", func() { h.doLight("check", "") })
	h.btn(lights, "", "Скачать 1,36 ГБ", 424, 277, 185, 45, "accent", func() { h.doLight("get", "") })
	h.btn(lights, "", "Из папки…", 621, 277, 156, 45, "", func() {
		if dir := desktop.Folder(h.hwnd, "Архив освещения, manifest-2 и SHA256SUMS"); dir != "" {
			h.doLight("import", dir)
		}
	})
	h.btn(lights, "", "Удалить", 789, 277, 161, 45, "warn", func() {
		if alert(h.hwnd, "Удалить карты KOTOR I из общего хранилища KJK? Это затронет и другие профили на этом компьютере.", 0x124) {
			h.doLight("remove", "")
		}
	})
	h.line(lights, "", "Сначала сверяем локации и контрольные суммы. После установки карты", 362)
	h.line(lights, "", "включатся автоматически. Для запуска без них выберите Enhanced.", 389)
	h.line(lights, "", "Для импорта нужны три файла из официального выпуска lighting-2.", 439)
	h.btn(lights, "", "Файлы и описание пакета   ↗", 264, 474, 299, 42, "accent", func() { browse(h.hwnd, lighting.ReleaseURL) })
}
func (h *hub) doLight(action, folder string) {
	if (action == "get" || action == "import") && !alert(h.hwnd, "Установить карты света KOTOR I в общий кэш KJK? Если набор уже есть, он будет заменён после проверки файлов.", 0x124) {
		return
	}
	h.work("Проверяем карты освещения…", action == "get" || action == "import", func(ctx context.Context, s session, report func(int, string)) (func(), error) {
		defer s.afterPlayer()
		var state lighting.State
		var err error
		switch action {
		case "get", "import":
			if action == "get" {
				state, err = lighting.Install(ctx, s.command, report)
			} else {
				state, err = lighting.Import(ctx, s.command, folder, report)
			}
		case "remove":
			err = lighting.Remove(ctx, s.command)
		default:
			state, err = lighting.Status(ctx, s.command)
		}
		if err != nil {
			return nil, err
		}
		return func() {
			caption := "Карты не установлены. Используйте обычное освещение Enhanced."
			if state.Broken {
				caption = "Пакет повреждён. Повторите установку."
			}
			if state.Installed {
				caption = fmt.Sprintf("Карты установлены. Локаций в наборе — %d.", state.Areas)
				if action == "get" || action == "import" {
					caption = fmt.Sprintf("Совпало локаций — %d, частично — %d.", state.Matching, state.Partial)
				}
			}
			h.put("lightInfo", caption)
			if action != "check" {
				h.change(func(x *session) { x.settings["display.lighting"] = choose(state.Installed, "baked", "enhanced") })
			} else {
				h.message("Проверка завершена")
			}
		}, nil
	})
}

var speedScenes = [...]struct {
	key   string
	scene benchmark.Scene
	width int
	note  string
}{
	{"benchPlain", benchmark.Dantooine, 132, "Открытая равнина. Сравнивайте только замеры одной сцены."},
	{"benchShip", benchmark.EndarSpire, 162, "Коридор с Траском и дымом. Сюжетные события отключены."},
	{"benchBay", benchmark.Manaan, 122, "Набережная Ахто. Камера направлена на воду у стены."},
	{"benchStreet", benchmark.Taris, 104, "Верхний город. Патруль и прохожие. Сюжетные события отключены."},
	{"benchCantina", benchmark.Cantina, 126, "Кантина Верхнего города Тариса."},
}

var fpsTargets = [...]int{30, 40, 60, 90, 120}

func (h *hub) selectTarget(target int) {
	h.benchFPS = target
	h.clearMeasurement()
	h.put("tuneSingle", fmt.Sprintf("Подбор для %d FPS", target))
	h.put("tuneRoute", fmt.Sprintf("%d FPS · три сцены", target))
	for _, fps := range fpsTargets {
		b := h.fields[fmt.Sprintf("goal%d", fps)]
		h.active[b] = fps == target
		invalidateWin.Call(b, 0, 1)
	}
}

func (h *hub) speedPage() {
	h.head(speed, "Тест производительности", "В каждой сцене 5 с прогрева и 8 с измерения на профиль.")
	x := 264
	for _, item := range speedScenes {
		h.btn(speed, item.key, item.scene.Name(), x, 149, item.width, 42, "", func() { h.selectScene(item.scene) })
		x += item.width + 10
	}
	h.txt(speed, "", "KJK отрисует сцену без окна игры. Подготовка может занять несколько минут.", 264, 197, 690, 23, 16, soft, false)
	h.txt(speed, "", "VSync, генерация кадров и дополнительные карты света в тесте отключены.", 264, 220, 690, 23, 16, soft, false)
	h.txt(speed, "", "Тест использует временные настройки и отдельную папку сохранений.", 264, 243, 690, 23, 16, soft, false)
	h.txt(speed, "", "Цель подбора, FPS", 264, 271, 184, 39, 16, snow, false)
	for i, fps := range fpsTargets {
		h.btn(speed, fmt.Sprintf("goal%d", fps), fmt.Sprint(fps), 460+100*i, 271, 90, 39, "", func() {
			h.selectTarget(fps)
		})
	}
	h.btn(speed, "", "Запустить тест", 264, 319, 204, 48, "accent", h.measure)
	h.btn(speed, "tuneSingle", "", 484, 319, 216, 48, "", h.tuneQuality)
	h.btn(speed, "tuneRoute", "", 716, 319, 234, 48, "", h.tuneRoute)
	h.txt(speed, "rate", "", 264, 373, 686, 38, 21, gold, true)
	h.line(speed, "frame", "Здесь появятся длительность кадра и результат замера.", 416)
	h.line(speed, "samples", "", 448)
	h.line(speed, "note", "", 493)
	h.selectTarget(60)
	h.selectScene(benchmark.Dantooine)
}
func (h *hub) clearMeasurement() {
	h.put("rate", "")
	h.put("frame", "Здесь появятся длительность кадра и результат замера.")
	h.put("samples", "")
}

func (h *hub) selectScene(scene benchmark.Scene) {
	h.benchScene = scene
	h.clearMeasurement()
	h.refreshScene()
	for _, item := range speedScenes {
		invalidateWin.Call(h.fields[item.key], 0, 1)
	}
}

func (h *hub) refreshScene() {
	for _, item := range speedScenes {
		selected := h.benchScene == item.scene
		h.active[h.fields[item.key]] = selected
		if selected {
			h.put("note", item.note)
		}
	}
}

func (s session) measureScene(ctx context.Context, scene benchmark.Scene, progress func(int, string)) (benchmark.Result, error) {
	return s.measureWithCache(ctx, scene, progress, benchmark.Cache{})
}
func (s session) measureWithCache(ctx context.Context, scene benchmark.Scene, progress func(int, string), cache benchmark.Cache) (benchmark.Result, error) {
	return s.measurePass(ctx, scene, progress, cache, benchmark.Offscreen)
}

func (s session) measurePass(ctx context.Context, scene benchmark.Scene, progress func(int, string), cache benchmark.Cache, pass benchmark.FramePass) (benchmark.Result, error) {
	s.settings = maps.Clone(s.settings)
	if choice := s.resolution(); scene != benchmark.Smoke && choice == (resolutionChoice{"borderless", ""}) {
		screen, _ := displayModes()
		s.settings["display.size"] = choice.measuredSize(screen)
	}
	var result benchmark.Result
	err := s.withCheckedProfile(ctx, func(profile, _ string) error {
		i := s.effective()
		var err error
		exe := filepath.Join(s.root, playerPath)
		result, err = benchmark.Run(ctx, benchmark.Config{
			Scene: scene, Exe: exe, Profile: profile, Cache: cache, Pass: pass,
			AwaitPipelines:    s.stockGearSupport,
			MergeTransparency: i.mergeTransparency, GuardTransparency: i.guardTransparency, Edges: i.edges, Motion: i.motion,
			Shaders: s.shaders(),
			K1:      i.K1, K2: i.K2, Settings: s.settings,
			Geometry: i.Geometry, Portraits: i.portraits, Detail: i.detail.flag(),
			Grass: choose(i.Preset == "lite", "lite", "full"),
		}, progress)
		// Wait on the worker, including cancellation. Windows may retain
		// an image lock after cmd.Wait, when no process remains to close.
		s.afterPlayer()
		return err
	})
	return result, err
}

func (h *hub) measure() {
	scene := h.benchScene
	h.clearMeasurement()
	h.work("Готовим сцену…", true, func(ctx context.Context, s session, progress func(int, string)) (func(), error) {
		result, err := s.measureScene(ctx, scene, progress)
		if err != nil {
			return nil, err
		}
		return func() {
			lines := strings.Split(result.String(), "\n")
			h.put("rate", lines[0])
			h.put("frame", lines[1])
			h.put("samples", lines[2])
			h.message("Тест завершён")
			alert(h.hwnd, result.String(), 0x40)
		}, nil
	})
}
