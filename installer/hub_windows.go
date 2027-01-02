package main

import (
	"bytes"
	"context"
	"image/jpeg"
	"maps"
	"runtime"
	"unsafe"

	"spirelight/benchmark"
	"spirelight/discover"
	"spirelight/internal/edition"
	"spirelight/mods"
)

const (
	hubW   = 984
	hubH   = 654
	rail   = 228
	canvas = 0x251a12
	side   = 0x1b110b
	card   = 0x37281c
	chosen = 0x53402b
	edge   = 0x574738
	gold   = 0x94dafe
	soft   = 0xd4bda9
	snow   = 0xfff8ef
	ice    = 0xeed999
	rose   = 0x9799ff
)
const (
	home = int(iota)
	video
	combat
	addons
	localize
	lights
	speed
	updates
	models
	catalog
	downloads
	nexus
	restoration
	portraits
	playtime
	detail
	effects
	scaling
	colour
	rays
	movement
	photos
	modProfiles
	uniforms
	environments
	gamepad
)

type hub struct {
	*ui
	s                      session
	fields                 map[string]uintptr
	nav                    map[uintptr]int
	active                 map[uintptr]bool
	queue                  chan func()
	cancelButton, launch   uintptr
	cancel                 context.CancelFunc
	stop                   context.CancelFunc
	avatar                 []byte
	bw, bh                 int
	items                  []mods.Entry
	cursor                 int
	versions               updateReport
	checking               bool
	modelSpeech, modelLids bool
	photoScene             int
	benchScene             benchmark.Scene
	benchFPS               int // Recommendation target for this launcher session, independent of the game cap.
}

func newHub(s session, demo bool) *hub {
	u := newUI()
	u.installed = s.base
	u.root = s.root
	u.demo = demo
	h := &hub{ui: u, s: s, fields: map[string]uintptr{}, active: map[uintptr]bool{}, nav: map[uintptr]int{}, queue: make(chan func(), 128)}
	u.hub = h
	return h
}
func launchWindow(root string) error {
	i, err := readRecord(root)
	if err != nil {
		return err
	}
	if err = trusted(root, i); err != nil {
		return err
	}
	s, err := loadSession(root, i)
	if err != nil {
		return err
	}
	// No window is open yet. A recently checked engine can still be locked.
	if err = retryPlayerBusy(context.Background(), s.ready); err != nil {
		return err
	}
	h := newHub(s, false)
	h.versions = localVersions(s)
	h.gpu, _ = discover.GPU()
	h.window()
	if s.p.AutoCheck {
		h.lookup(true)
	}
	h.loop()
	if h.stop != nil {
		h.stop()
	}
	return nil
}

// The art is the repository's existing cover, rendered through a native DIB.
func (h *hub) loadArt() {
	raw, err := resources.ReadFile("assets/cover.jpg")
	if err != nil {
		return
	}
	img, err := jpeg.Decode(bytes.NewReader(raw))
	if err != nil {
		return
	}
	h.bw, h.bh = img.Bounds().Dx(), img.Bounds().Dy()
	h.avatar = make([]byte, h.bw*h.bh*4)
	for y := 0; y < h.bh; y++ {
		for x := 0; x < h.bw; x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			p := (y*h.bw + x) * 4
			h.avatar[p], h.avatar[p+1], h.avatar[p+2] = byte(b>>8), byte(g>>8), byte(r>>8)
		}
	}
}
func (h *hub) paint(dc uintptr) {
	fill := func(x, y, w, d int, c uintptr) {
		b := rect{int32(h.px(x)), int32(h.px(y)), int32(h.px(x + w)), int32(h.px(y + d))}
		user32.NewProc("FillRect").Call(dc, uintptr(unsafe.Pointer(&b)), h.brush(c))
	}
	fill(0, 0, hubW, hubH, canvas)
	fill(0, 0, rail, hubH, side)
	fill(rail, 0, 1, hubH, card)
	fill(22, 99, 184, 1, card)
	fill(22, 559, 184, 1, card)
	for n := -17; n <= 17; n++ {
		a := n
		if a < 0 {
			a = -a
		}
		w := 1 + (17-a)*(17-a)*12/289
		fill(39-w, 47+n, 2*w, 1, gold)
	}
	if h.page == home && len(h.avatar) > 0 {
		hdr := struct {
			size         uint32
			w, h         int32
			planes, bits uint16
			other        [6]uint32
		}{size: 40, w: int32(h.bw), h: -int32(h.bh), planes: 1, bits: 32}
		gdi32.NewProc("SetStretchBltMode").Call(dc, 4)
		gdi32.NewProc("SetBrushOrgEx").Call(dc, 0, 0, 0)
		gdi32.NewProc("StretchDIBits").Call(dc, h.px(rail), 0, h.px(hubW)-h.px(rail), h.px(378), 0, 0, uintptr(h.bw), uintptr(h.bh), uintptr(unsafe.Pointer(&h.avatar[0])), uintptr(unsafe.Pointer(&hdr)), 0, 0xcc0020)
		runtime.KeepAlive(h.avatar)
		fill(rail, 378, hubW-rail, 2, gold)
		fill(491, 426, 1, 65, edge)
		fill(711, 426, 1, 65, edge)
	}
	fill(rail+32, 559, hubW-rail-64, 1, edge)
	if h.percent > 0 {
		fill(rail+32, 558, (hubW-rail-64)*h.percent/100, 3, gold)
	}
}

func (h *hub) draw(item *drawItem) {
	b := item.box
	btn := item.child
	bg, fg := uintptr(card), uintptr(snow)
	size, strong, flags := 16, true, uintptr(0x8825)
	typ := h.types[btn]
	switch typ {
	case "nav":
		bg, fg = side, soft
		flags = 0x8824
		section := h.page
		if section == gamepad {
			section = combat
		}
		if section == playtime {
			section = home
		}
		if section == detail || section == effects || section == scaling || section == colour || section == rays || section == movement || section == photos {
			section = video
		}
		if section == downloads {
			section = localize
		}
		if section == models || section == catalog || section == nexus || section == restoration || section == portraits || section == modProfiles || section == uniforms || section == environments {
			section = addons
		}
		if section == h.nav[btn] {
			bg, fg = chosen, gold
		}
	case "ghost":
		bg, fg = canvas, ice
	case "warn":
		bg, fg = card, rose
	case "play":
		bg, fg = gold, side
		size = 20
	case "small":
		size = 14
	case "accent":
		bg, fg = chosen, ice
	}
	if h.active[btn] {
		bg, fg = gold, side
	}
	if item.state&1 != 0 {
		bg, fg = ice, side
	}
	if item.state&4 != 0 {
		bg, fg = canvas, edge
	}
	fill := user32.NewProc("FillRect")
	fill.Call(item.dc, uintptr(unsafe.Pointer(&b)), h.brush(bg))
	if typ == "nav" {
		if fg == gold {
			line := b
			line.r = line.l + int32(h.px(3))
			fill.Call(item.dc, uintptr(unsafe.Pointer(&line)), h.brush(gold))
		}
		b.l += int32(h.px(16))
	}
	gdi32.NewProc("SetBkMode").Call(item.dc, 1)
	gdi32.NewProc("SetTextColor").Call(item.dc, fg)
	prev, _, _ := gdi32.NewProc("SelectObject").Call(item.dc, h.font(size, strong))
	p := utf(get(btn))
	user32.NewProc("DrawTextW").Call(item.dc, uintptr(unsafe.Pointer(p)), ^uintptr(0), uintptr(unsafe.Pointer(&b)), flags)
	runtime.KeepAlive(p)
	gdi32.NewProc("SelectObject").Call(item.dc, prev)
	if item.state&16 != 0 {
		b = item.box
		b.l += 3
		b.r -= 3
		b.t += 3
		b.b -= 3
		user32.NewProc("DrawFocusRect").Call(item.dc, uintptr(unsafe.Pointer(&b)))
	}
}
func (h *hub) txt(page int, key, text string, x, y, w, height, size int, color uintptr, strong bool) uintptr {
	t := h.label(page, text, x, y, w, height, size, color, strong)
	bg := uintptr(canvas)
	if x < rail {
		bg = side
	}
	h.labels[t] = [2]uintptr{color, bg}
	if key != "" {
		h.fields[key] = t
	}
	return t
}
func (h *hub) btn(page int, key, title string, x, y, w, height int, kind string, fn func()) uintptr {
	b := h.button(page, title, x, y, w, height, kind, fn)
	if key != "" {
		h.fields[key] = b
	}
	return b
}
func (h *hub) put(key, text string)             { set(h.fields[key], text) }
func (h *hub) line(p int, key, t string, y int) { h.txt(p, key, t, 264, y, 690, 27, 16, soft, false) }
func (h *hub) sub(p int, t string, y int)       { h.txt(p, "", t, 264, y, 690, 29, 18, snow, true) }
func (h *hub) head(p int, title, desc string) {
	h.headWidth(p, title, desc, 690)
}

func (h *hub) headWidth(p int, title, desc string, width int) {
	h.txt(p, "", "KOTOR I     /     SPIRE LIGHT", 264, 27, 650, 23, 13, gold, true)
	h.txt(p, "", title, 262, 56, width, 48, 33, snow, true)
	if desc != "" {
		h.line(p, "", desc, 111)
	}
}
func (h *hub) layout() {
	h.loadArt()
	h.txt(-1, "", "SPIRE LIGHT", 64, 24, 155, 33, 22, snow, true)
	h.txt(-1, "", "KOTOR  I", 65, 56, 134, 18, 13, soft, true)
	for j, label := range []string{"Главная", "Графика", "Боевая система", "Моды", "Русификаторы", "Освещение", "Тест FPS", "Обновления"} {
		b := h.btn(-1, "", label, 14, 122+j*51, 200, 45, "nav", func() { h.show(j) })
		h.nav[b] = j
	}
	h.txt(-1, "", choose(launcherOnly == "dev" || !h.s.guardSupport, "Spire Light  1.5 dev", edition.Label), 28, 581, 190, 25, 16, snow, true)
	h.txt(-1, "", "KJK  0.26.1   /   x64", 28, 610, 188, 23, 14, soft, false)
	h.launch = h.btn(-1, "", "Играть", 748, 581, 203, 52, "play", h.playGame)
	h.cancelButton = h.btn(-1, "", "Отменить", 748, 581, 203, 52, "warn", func() {
		if h.cancel != nil {
			h.cancel()
			h.message("Останавливаем операцию…")
		}
	})
	h.status = h.txt(-1, "", "Готово к запуску", 262, 577, 468, 29, 16, snow, true)
	h.txt(-1, "updateLine", "", 262, 607, 465, 23, 14, soft, false)
	h.put("updateLine", "Настройки сохраняются автоматически")
	for _, row := range []struct {
		x, w       int
		title, key string
	}{{264, 220, "ГРАФИКА", "preset"}, {516, 187, "БОЕВАЯ СИСТЕМА", "mode"}, {738, 212, "ИСТОЧНИК KOTOR I", "language"}} {
		h.txt(home, "", row.title, row.x, 427, row.w, 22, 13, gold, true)
		h.txt(home, row.key, "", row.x, 455, row.w, 34, 19, snow, true)
	}
	h.txt(home, "gpu", h.gpu, 264, 506, 460, 25, 15, soft, false)
	h.btn(home, "", "Время в Steam", 748, 497, 203, 42, "accent", func() { h.show(playtime) })
	h.videoPage()
	h.effectsPage()
	h.scalingPage()
	h.colourPage()
	h.rayPage()
	h.motionPage()
	h.photoPage()
	h.combatPage()
	h.gamepadPage()
	h.modPages()
	h.environmentPage()
	h.languagePage()
	h.lightPage()
	h.speedPage()
	h.updatesPage()
	h.catalogPage()
	h.downloadsPage()
	h.nexusPage()
	h.restorationPage()
	h.portraitPage()
	h.uniformPage()
	h.playtimePage()
	h.detailPage()
}
func (h *hub) message(t string) { set(h.status, t) }
func (h *hub) show(page int) {
	h.page = page
	for _, b := range h.all {
		v := h.pages[b] == -1 || h.pages[b] == page
		if b == h.cancelButton {
			v = false
		}
		visible(b, v)
	}
	h.refresh()
}
func (h *hub) refresh() {
	p := h.s.p
	opts := h.s.settings
	for k := range h.active {
		delete(h.active, k)
	}
	h.put("preset", map[string]string{"lite": "Лёгкая", "balanced": "Сбалансированная", "high": "Высокая"}[p.Preset])
	h.active[h.fields[p.Preset]] = true
	mode := opts["game.combat_mode"]
	val := map[string]string{classic: "Classic KOTOR", "ja": "Jedi Academy", "advanced": "Advanced"}[mode]
	if val == "" {
		val = "Из профиля KJK"
	}
	h.put("mode", val)
	h.put("combatHint", h.s.combatHint())
	h.active[h.fields[mode]] = true
	h.put("jaFolder", fallback(opts["install.ja"], "Папка не выбрана"))
	h.put("language", choose(p.K1R, "K1 Restoration", choose(p.Russian, "Локализация", "Основная папка")))
	h.put("k1rPath", fallback(p.K1RPath, "Папка с K1R ещё не выбрана"))
	h.put("k1rState", choose(p.K1R, "Активна кампания K1R   ·   Сохранения отдельно", "Кампания K1R выключена"))
	h.put("k1rOpen", choose(p.K1R, "K1R   ·   Вкл.", "Сюжет  ·  K1R"))
	h.active[h.fields["k1rOpen"]] = p.K1R
	h.active[h.fields["k1rOn"]] = p.K1R
	h.active[h.fields["k1rOff"]] = !p.K1R
	h.put("langPath", fallback(p.RussianK1, h.s.base.K1))
	h.active[h.fields["original"]] = !p.Russian && !p.K1R
	h.active[h.fields["russian"]] = p.Russian && !p.K1R
	h.active[h.fields["standardLight"]] = opts["display.lighting"] != "baked"
	h.active[h.fields["mapsLight"]] = opts["display.lighting"] == "baked"
	for k, v := range map[string]bool{"ship": p.Ship, "haze": p.Haze, "chars": p.Characters, "mesh": p.Geometry, "override": p.UseOverride, "auto": p.AutoCheck, "pbr": opts["display.pbr"] == "true", "grass": opts["display.grass"] == "true", "mouse": opts["game.controls_preset"] == "modern"} {
		h.active[h.fields[k]] = v
		h.put(k, choose(v, "Вкл.", "Выкл."))
	}
	for _, row := range graphicRows {
		h.put(row.key, row.label(opts[row.key]))
	}
	h.refreshMods()
	h.refreshProfiles()
	h.refreshMaterials()
	h.refreshEffects()
	h.refreshScaling()
	h.refreshColour()
	h.refreshMotion()
	h.refreshGamepad()
	h.put("photoKey", photoHint(opts["key.photo_mode"]))
	shutter, focus := cameraHints(opts, h.s.lensSupport)
	h.put("photoShutter", shutter)
	h.put("photoFocus", focus)
	h.refreshScene()
	h.refreshDetail()
	h.refreshPortrait()
	h.refreshUpdates()
	for _, b := range h.all {
		if _, ok := h.types[b]; ok {
			invalidateWin.Call(b, 0, 1)
		}
	}
	invalidateWin.Call(h.hwnd, 0, 1)
}
func choose(ok bool, yes, no string) string {
	if ok {
		return yes
	}
	return no
}
func fallback(v, d string) string { return choose(v != "", v, d) }
func (h *hub) fail(err error) {
	h.message("Действие не выполнено")
	alert(h.hwnd, err.Error(), 0x30)
}
func (h *hub) change(fn func(*session)) {
	s := h.s
	s.settings = maps.Clone(s.settings)
	fn(&s)
	if err := s.store(""); err != nil {
		h.fail(err)
		return
	}
	if !maps.Equal(h.s.settings, s.settings) || h.s.p.Motion != s.p.Motion || h.s.p.Edges != s.p.Edges || h.s.shaders() != s.shaders() {
		h.clearMeasurement()
	}
	h.s = s
	h.refresh()
	h.message("Настройки сохранены")
}
func (h *hub) async(fn func()) {
	h.queue <- fn
	postMsg.Call(h.hwnd, wmEvent, 0, 0)
}

type job func(context.Context, session, func(int, string)) (func(), error)

// A cancelled benchmark can release its image after the window becomes
// interactive. Wait on the worker and retry only the check, never the job.
func (s session) runJob(ctx context.Context, do job, report func(int, string)) (func(), error) {
	if err := retryPlayerBusy(ctx, s.ready); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return do(ctx, s, report)
}

func (h *hub) work(title string, canCancel bool, do job) {
	h.receiving(true)
	h.percent = 0
	h.message(title)
	ctx, stop := context.WithCancel(context.Background())
	h.cancel = stop
	if canCancel {
		visible(h.launch, false)
		visible(h.cancelButton, true)
		enableWin.Call(h.cancelButton, 1)
	}
	s := h.s
	s.settings = maps.Clone(s.settings)
	go func() {
		next, err := s.runJob(ctx, do, func(n int, t string) {
			h.async(func() {
				h.percent = min(max(n, 0), 100)
				h.message(t)
				invalidateWin.Call(h.hwnd, 0, 0)
				if h.page == lights && n >= 86 {
					enableWin.Call(h.cancelButton, 0)
				}
			})
		})
		cancelled := ctx.Err() != nil
		stop()
		h.async(func() {
			h.cancel = nil
			h.receiving(false)
			h.percent = 0
			visible(h.cancelButton, false)
			visible(h.launch, true)
			h.refresh()
			if err != nil {
				if cancelled {
					h.message("Операция отменена")
				} else if err == errPlayerBusy {
					h.message(err.Error())
				} else {
					h.fail(err)
				}
			} else if next != nil {
				next()
			} else {
				h.message("Готово")
			}
		})
	}()
}
func (h *hub) playGame() {
	h.work("Проверяем профиль KOTOR I…", false, func(ctx context.Context, s session, _ func(int, string)) (func(), error) {
		return func() { postMsg.Call(h.hwnd, 0x10, 0, 0) }, s.play(ctx)
	})
}
