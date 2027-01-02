package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"spirelight/characters"
	"spirelight/desktop"
	"spirelight/discover"
)

const (
	winWidth  = 780
	winHeight = 600
)

type event struct {
	percent int
	text    string
	done    bool
	err     error
	remove  bool
}
type ui struct {
	hub          *hub
	openLauncher bool
	installer
	instance, hwnd                                                                         uintptr
	dpi, page, percent                                                                     int
	all                                                                                    []uintptr
	labels                                                                                 map[uintptr][2]uintptr
	types                                                                                  map[uintptr]string
	actions                                                                                map[uintptr]func()
	pages                                                                                  map[uintptr]int
	brushes                                                                                map[uintptr]uintptr
	fonts                                                                                  map[int]uintptr
	quality                                                                                map[string]uintptr
	k1, k2, details, geometry, shortcut, models, keep, status, primary, remove, playButton uintptr
	paths                                                                                  map[string]uintptr
	inputs                                                                                 map[string]string
	installed                                                                              installation
	path1, path2, preset, gpu                                                              string
	busy, demo                                                                             bool
	events                                                                                 chan event
}

func newUI() *ui {
	return &ui{labels: map[uintptr][2]uintptr{}, types: map[uintptr]string{}, actions: map[uintptr]func(){},
		pages: map[uintptr]int{}, brushes: map[uintptr]uintptr{}, fonts: map[int]uintptr{}, quality: map[string]uintptr{},
		paths: map[string]uintptr{}, inputs: map[string]string{}, events: make(chan event, 64)}
}
func (u *ui) layout() {
	u.label(-1, "SPIRE LIGHT", 88, 10, 436, 39, 30, white, true)
	caption := "KOTOR I    /    KJK 0.26.1    /    Графические улучшения"
	if !u.demo && !u.data.patched() {
		caption = "KOTOR I    /    KJK 0.26.1    /    Базовая сборка"
	}
	u.label(-1, caption, 90, 48, 535, 25, 15, mint, false)
	u.button(-1, "Версии   ↗", 640, 23, 110, 39, "dark", func() { browse(u.hwnd, releases) })
	u.label(0, "Расположение игр", 32, 104, 300, 30, 21, ink, true)
	u.label(0, "Нужны обе части. Папки игр останутся без изменений.", 265, 107, 490, 25, 15, dim, false)
	for k, name := range []string{"KOTOR I", "KOTOR II"} {
		y := 146 + 40*k
		u.label(0, name, 32, y, 85, 30, 16, ink, true)
		v := u.edit(0, []string{u.path1, u.path2}[k], 126, y, 512, 31)
		if k == 0 {
			u.k1 = v
		} else {
			u.k2 = v
		}
		u.button(0, "Выбрать…", 648, y, 100, 31, "normal", func() {
			if p := desktop.Folder(u.hwnd, "Папка "+name); p != "" {
				set(v, p)
				u.summarize()
			}
		})
	}

	u.label(0, "Графика", 32, 234, 120, 31, 21, ink, true)
	u.label(0, u.gpu, 158, 237, 585, 25, 15, dim, false)
	for j, k := range []string{"lite", "balanced", "high"} {
		label := []string{"Лёгкая", "Сбалансированная", "Высокая"}[j]
		u.quality[k] = u.button(0, label, 32+242*j, 274, 232, 38, "tab", func() { u.preset = k; u.summarize() })
	}
	u.details = u.label(0, "", 32, 319, 720, 24, 15, dim, false)
	u.geometry = u.check(0, "Сглаживание лиц, волос и одежды", 33, 355, 374, u.installed.Product == "" || u.installed.Geometry, nil)
	u.shortcut = u.check(0, "Ярлык на рабочем столе", 446, 355, 300, u.installed.Product == "" || u.installed.Shortcut, nil)
	u.label(0, "Модели сообщества", 32, 400, 358, 30, 20, ink, true)
	u.label(0, "Можно добавить свои ZIP и папки с модами.", 32, 433, 467, 24, 15, dim, false)
	u.models = u.button(0, "", 510, 404, 238, 44, "normal", func() { u.switchPage(1) })
	u.label(0, "Установка   ·   "+u.root, 32, 461, 714, 24, 14, dim, false)

	u.label(1, "Модели сообщества", 32, 102, 416, 32, 22, ink, true)
	u.label(1, "Распакуйте 7z и RAR. Одну папку можно выбрать в нескольких строках. Мантии — в последней.", 32, 137, 721, 24, 14, dim, false)
	for j, src := range characters.Sources {
		y := 165 + j*36
		u.label(1, src.Label, 32, y, 189, 32, 15, ink, true)
		if src.URL == "" {
			u.label(1, src.Author, 235, y, 127, 32, 15, dim, false)
		} else {
			u.button(1, src.Author+"  ↗", 223, y, 139, 32, "link", func() { browse(u.hwnd, src.URL) })
		}
		u.paths[src.Key] = u.label(1, "—", 375, y, 164, 32, 14, dim, false)
		u.button(1, "Папка", 545, y, 76, 32, "normal", func() {
			if p := desktop.Folder(u.hwnd, src.Label); p != "" {
				u.assign(src.Key, p)
			}
		})
		u.button(1, "ZIP", 628, y, 59, 32, "normal", func() {
			if p := desktop.Zip(u.hwnd, src.Label); p != "" {
				u.assign(src.Key, p)
			}
		})
		u.button(1, "×", 694, y, 54, 32, "normal", func() { u.assign(src.Key, "") })
	}
	u.keep = u.check(1, "Сохранить ранее установленные модели", 32, 452, 489, u.installed.Models, func() {
		if checked(u.keep) {
			for k := range u.inputs {
				u.assign(k, "")
			}
		}
		u.summarize()
	})

	u.status = u.label(-1, "", 32, 504, 718, 30, 15, ink, false)
	u.remove = u.button(0, "Удалить", 32, 542, 115, 41, "delete", func() { u.run(true) })
	u.playButton = u.button(0, "Открыть лаунчер", 309, 542, 211, 41, "normal", func() {
		u.openLauncher = true
		postMsg.Call(u.hwnd, 0x10, 0, 0)
	})
	u.primary = u.button(0, "Установить", 531, 542, 217, 41, "primary", func() { u.run(false) })
	u.button(1, "Готово", 531, 542, 217, 41, "primary", func() { u.switchPage(0) })
	u.label(1, "Изменения вступят в силу после установки.", 32, 548, 490, 24, 15, dim, false)
}

func (u *ui) assign(key, p string) {
	if p == "" {
		delete(u.inputs, key)
		set(u.paths[key], "—")
	} else {
		// Keep the requested smoothing setting. effectiveDetail pauses it only
		// when the active pack actually contains conflicting meshes.
		u.inputs[key] = p
		set(u.paths[key], filepath.Base(p))
		toggle(u.keep, false)
	}
	u.summarize()
}

func (u *ui) summarize() {
	detail := map[string]string{
		"lite":     "Эндар Спайр Lite   ·   отражения в половинном разрешении   ·   лёгкие тени и дымка",
		"balanced": "Эндар Спайр Full   ·   отражения в половинном разрешении   ·   высокие тени",
		"high":     "Эндар Спайр Full   ·   отражения в полном разрешении   ·   высокие тени и объёмный свет",
	}
	set(u.details, detail[u.preset])
	for _, b := range u.quality {
		invalidateWin.Call(b, 0, 0)
	}
	text := "Добавить модели…"
	if u.installed.Models && checked(u.keep) {
		text = "Оставить установленные"
	} else if n := len(u.inputs); n > 0 {
		text = fmt.Sprintf("Выбрано  %d из %d", n, len(characters.Sources))
	}
	set(u.models, text)
	if u.page == 1 {
		set(u.status, "Файлы авторов скачиваются отдельно. Для замены комплекта выберите все нужные источники.")
	} else if get(u.k1) == "" || get(u.k2) == "" {
		set(u.status, "Выберите недостающие игры вручную.")
	} else {
		set(u.status, "Пакет "+version+"   ·   Профиль KOTOR I   ·   Дымка Дантуина включена")
	}
	if u.installed.Product != "" {
		set(u.primary, "Обновить установку")
	} else {
		set(u.primary, "Установить")
	}
}

func (u *ui) switchPage(p int) {
	u.page = p
	u.summarize()
	for _, v := range u.all {
		show := u.pages[v] == -1 || u.pages[v] == p
		if (v == u.playButton || v == u.remove) && u.installed.Product == "" {
			show = false
		}
		if v == u.keep && !u.installed.Models {
			show = false
		}
		if v == u.geometry && !u.demo && !u.data.patched() {
			show = false
		}
		visible(v, show)
	}
	invalidateWin.Call(u.hwnd, 0, 0)
}

func (u *ui) notify(e event) {
	u.events <- e
	postMsg.Call(u.hwnd, wmEvent, 0, 0)
}

// A background version lookup can overlap a job and outlive it. Both
// share the result queue, but only the job should disable controls.
func (u *ui) waitingForResult() bool {
	return u.busy || u.hub != nil && u.hub.checking
}

func (u *ui) syncWorkTimer() {
	if u.hwnd == 0 {
		return
	}
	if u.waitingForResult() {
		user32.NewProc("SetTimer").Call(u.hwnd, workTimer, 250, 0)
	} else {
		user32.NewProc("KillTimer").Call(u.hwnd, workTimer)
	}
}

func (u *ui) receiving(active bool) {
	u.busy = active
	u.syncWorkTimer()
	var on uintptr = 1
	if active {
		on = 0
	}
	for _, h := range u.all {
		if _, static := u.labels[h]; !static || h == u.geometry || h == u.shortcut || h == u.keep {
			enableWin.Call(h, on)
		}
	}
}

func (u *ui) run(remove bool) {
	o := options{K1: strings.Trim(strings.TrimSpace(get(u.k1)), "\""), K2: strings.Trim(strings.TrimSpace(get(u.k2)), "\""),
		Geometry: checked(u.geometry), Shortcut: checked(u.shortcut), Preset: u.preset, Inputs: u.inputs, KeepModels: u.installed.Models && checked(u.keep)}
	if remove {
		if !alert(u.hwnd, "Удалить движок, графические пакеты и ярлык Spire Light? Сохранения, настройки и файлы Steam останутся.", 0x124) {
			return
		}
	} else {
		if err := discover.Validate(o.K1, o.K2); err != nil {
			alert(u.hwnd, err.Error(), 0x30)
			return
		}
		if u.installed.Models && !o.KeepModels {
			msg := "Заменить прежний комплект персонажей выбранными источниками?"
			if len(o.Inputs) == 0 {
				msg = "Установить графику без ранее выбранных моделей персонажей?"
			}
			if !alert(u.hwnd, msg+" Исходные архивы останутся на месте.", 0x124) {
				return
			}
		}
	}
	u.receiving(true)
	task := u.installer
	task.report = func(n int, t string) { u.notify(event{percent: n, text: t}) }
	go func() {
		end := event{done: true, remove: remove}
		if remove {
			end.err = task.uninstall()
		} else {
			end.text, end.err = task.install(o)
		}
		u.notify(end)
	}()
}

func (u *ui) receive(e event) {
	if !e.done {
		u.percent = e.percent
		set(u.status, fmt.Sprintf("%d %%   ·   %s", e.percent, e.text))
		invalidateWin.Call(u.hwnd, 0, 0)
		return
	}
	u.receiving(false)
	u.installed, _ = readRecord(u.root)
	if e.err == nil {
		u.path1, u.path2 = get(u.k1), get(u.k2)
		for key := range u.inputs {
			u.assign(key, "")
		}
		toggle(u.keep, u.installed.Models)
	}
	u.switchPage(0)
	switch {
	case e.err != nil:
		u.percent = 0
		set(u.status, "Операция остановлена. Проверьте сообщение установщика.")
		if errors.Is(e.err, missingRuntime) {
			if alert(u.hwnd, e.err.Error()+"\n\nОткрыть страницу загрузки Microsoft?", 0x124) {
				browse(u.hwnd, "https://learn.microsoft.com/ru-ru/cpp/windows/latest-supported-vc-redist?view=msvc-170")
			}
		} else {
			alert(u.hwnd, e.err.Error(), 0x10)
		}
	case e.remove:
		set(u.status, "Spire Light удалён. Сохранения и настройки оставлены в папке User.")
	default:
		set(u.status, "Готово. Откройте лаунчер Spire Light и выберите «Играть».")
		if e.text != "" {
			alert(u.hwnd, e.text, 0x30)
		}
	}
	invalidateWin.Call(u.hwnd, 0, 0)
}

func demoWindow(page int) uintptr {
	u := newUI()
	u.demo = true
	u.page = page
	u.root = `C:\Users\Player\AppData\Local\SpireLight`
	u.path1 = `D:\SteamLibrary\steamapps\common\swkotor`
	u.path2 = `D:\SteamLibrary\steamapps\common\Knights of the Old Republic II`
	u.gpu = "AMD Radeon Graphics"
	u.preset = "balanced"
	u.window()
	return u.hwnd
}

// Set by -X only for launcher builds without the installer payload.
// Opening such a binary must never start a second installation.
var launcherOnly string

func start() error {
	base := os.Getenv("LOCALAPPDATA")
	if !filepath.IsAbs(base) {
		return fmt.Errorf("Windows не указала локальную папку приложений.")
	}
	root := filepath.Join(base, "SpireLight")
	self, err := os.Executable()
	if err != nil {
		return err
	}
	apply := len(os.Args) == 4 && os.Args[1] == "--apply-release"
	resume := len(os.Args) == 3 && os.Args[1] == "--after-update"
	steam := len(os.Args) > 1 && os.Args[1] == steamFlag
	unlock, ok := acquire(apply || resume)
	defer unlock()
	if !ok {
		if steam {
			return fmt.Errorf("Закройте лаунчер Spire Light и игру, затем снова нажмите «Играть» в Steam.")
		}
		return fmt.Errorf("Закройте предыдущее окно установки Spire Light.")
	}
	if err := recoverUpgrade(root); err != nil {
		return err
	}
	if steam {
		if !strings.EqualFold(self, filepath.Join(root, launcherPath)) {
			return fmt.Errorf("Для Steam нужна установленная копия Spire Light. Скопируйте команду с главной страницы лаунчера.")
		}
		return launchFromSteam(root, os.Args[2:])
	}
	if resume && strings.EqualFold(self, filepath.Join(root, launcherPath)) {
		finishUpdate(root, os.Args[2])
	}
	if launcherOnly == "dev" || (len(os.Args) > 1 && os.Args[1] == "--play") || strings.EqualFold(self, filepath.Join(root, launcherPath)) {
		return launchWindow(root)
	}
	p, err := bundled()
	if err != nil {
		return err
	}
	u := newUI()
	u.installer = installer{root: root, self: self, data: p, inspect: validateProfile}
	if apply {
		u.installer.report = func(_ int, _ string) {}
		return u.installer.applyRelease(os.Args[2], os.Args[3])
	}
	u.path1, u.path2 = discover.Detect()
	u.gpu, u.preset = discover.GPU()
	if u.gpu == "" {
		u.gpu = "Профиль можно изменить перед установкой"
	}
	if old, e := readRecord(root); e == nil {
		u.installed = old
		u.preset = old.Preset
		if session, err := loadSession(root, old); err == nil {
			u.preset = session.p.Preset
			u.installed.Geometry = session.p.Geometry
		}
		if discover.Validate(old.K1, old.K2) == nil {
			u.path1, u.path2 = old.K1, old.K2
		}
	}
	u.window()
	u.loop()
	if u.openLauncher {
		return launchWindow(root)
	}
	return nil
}

func main() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := start(); err != nil {
		if code, ok := err.(gameExit); ok {
			os.Exit(int(code))
		}
		if len(os.Args) > 1 && os.Args[1] == steamFlag {
			// start has already released the instance lock. A forgotten
			// startup error must not keep Steam in a session indefinitely.
			time.AfterFunc(20*time.Second, func() { os.Exit(1) })
			alert(0, err.Error(), 0x10)
			os.Exit(1)
		}
		alert(0, err.Error(), 0x10)
	}
}
