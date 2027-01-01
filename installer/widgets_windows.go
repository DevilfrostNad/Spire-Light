package main

// Small, native Windows 10/11 UI. All controls and dialogs stay on the
// message-loop thread. File operations post progress from a worker.

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

var (
	user32        = syscall.NewLazyDLL("user32.dll")
	gdi32         = syscall.NewLazyDLL("gdi32.dll")
	kernel32      = syscall.NewLazyDLL("kernel32.dll")
	sendMsg       = user32.NewProc("SendMessageW")
	postMsg       = user32.NewProc("PostMessageW")
	createWin     = user32.NewProc("CreateWindowExW")
	showWin       = user32.NewProc("ShowWindow")
	setText       = user32.NewProc("SetWindowTextW")
	invalidateWin = user32.NewProc("InvalidateRect")
	enableWin     = user32.NewProc("EnableWindow")
	deleteObject  = gdi32.NewProc("DeleteObject")
	mainProc      = syscall.NewCallback(dispatch)
	windowClass   = utf("SpireLightSetup1")
	current       *ui
)

func utf(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }
func set(h uintptr, s string) {
	p := utf(s)
	setText.Call(h, uintptr(unsafe.Pointer(p)))
	runtime.KeepAlive(p)
}
func get(h uintptr) string {
	n, _, _ := user32.NewProc("GetWindowTextLengthW").Call(h)
	b := make([]uint16, n+1)
	user32.NewProc("GetWindowTextW").Call(h, uintptr(unsafe.Pointer(&b[0])), n+1)
	return syscall.UTF16ToString(b)
}
func toggle(h uintptr, on bool) {
	var x uintptr
	if on {
		x = 1
	}
	sendMsg.Call(h, 241, x, 0)
}
func checked(h uintptr) bool { x, _, _ := sendMsg.Call(h, 240, 0, 0); return x == 1 }
func visible(h uintptr, b bool) {
	var x uintptr
	if b {
		x = 5
	}
	showWin.Call(h, x)
}
func alert(h uintptr, text string, style uintptr) bool {
	name, msg := utf("Spire Light"), utf(text)
	r, _, _ := user32.NewProc("MessageBoxW").Call(h, uintptr(unsafe.Pointer(msg)), uintptr(unsafe.Pointer(name)), style)
	runtime.KeepAlive(msg)
	runtime.KeepAlive(name)
	return r == 6
}
func browse(h uintptr, target string) {
	p := utf(target)
	res, _, _ := syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteW").Call(h, 0, uintptr(unsafe.Pointer(p)), 0, 0, 1)
	runtime.KeepAlive(p)
	if res <= 32 {
		alert(h, target, 0x40)
	}
}

type rect struct{ l, t, r, b int32 }
type drawItem struct {
	kind, id, index, action, state uint32
	child, dc                      uintptr
	box                            rect
	data                           uintptr
}
type winClass struct {
	style                              uint32
	procedure                          uintptr
	clsExtra, winExtra                 int32
	instance, icon, cursor, background uintptr
	menu, name                         *uint16
}
type message struct {
	window  uintptr
	id      uint32
	wp, lp  uintptr
	time    uint32
	x, y    int32
	private uint32
}
type paintStruct struct {
	dc              uintptr
	erase           int32
	area            rect
	restore, update int32
	reserved        [32]byte
}

const (
	// COLORREF stores blue in the high byte.
	navy      = 0x342317
	paper     = 0xf9f7f3
	white     = 0xffffff
	teal      = 0x655100
	sea       = 0x776000
	ink       = 0x392817
	dim       = 0x705f4b
	pale      = 0xebe3d9
	mint      = 0xdec594
	amber     = 0x84cdff
	danger    = 0x3636a2
	wmEvent   = 0x8002
	wmTimer   = 0x0113
	workTimer = 1
)

func (u *ui) px(n int) uintptr { return uintptr((n*u.dpi + 48) / 96) }
func (u *ui) brush(rgb uintptr) uintptr {
	if b := u.brushes[rgb]; b != 0 {
		return b
	}
	b, _, _ := gdi32.NewProc("CreateSolidBrush").Call(rgb)
	u.brushes[rgb] = b
	return b
}
func (u *ui) font(height int, strong bool) uintptr {
	key := height
	weight := uintptr(400)
	if strong {
		key += 100
		weight = 600
	}
	if f := u.fonts[key]; f != 0 {
		return f
	}
	p := utf("Segoe UI")
	f, _, _ := gdi32.NewProc("CreateFontW").Call(-u.px(height), 0, 0, 0, weight, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(p)))
	runtime.KeepAlive(p)
	u.fonts[key] = f
	return f
}

func (u *ui) add(page int, kind, text string, style, ex uintptr, x, y, w, h, size int, strong bool) uintptr {
	id := uintptr(len(u.all) + 101)
	k, p := utf(kind), utf(text)
	hnd, _, err := createWin.Call(ex, uintptr(unsafe.Pointer(k)), uintptr(unsafe.Pointer(p)), 0x40000000|style, u.px(x), u.px(y), u.px(w), u.px(h), u.hwnd, id, u.instance, 0)
	runtime.KeepAlive(k)
	runtime.KeepAlive(p)
	if hnd == 0 {
		panic(fmt.Sprintf("Windows %s: %v", kind, err))
	}
	sendMsg.Call(hnd, 0x30, u.font(size, strong), 0)
	u.all = append(u.all, hnd)
	u.pages[hnd] = page
	return hnd
}
func (u *ui) label(page int, text string, x, y, w, h, size int, fg uintptr, strong bool) uintptr {
	v := u.add(page, "STATIC", text, 0x4000|0x80|0x200, 0, x, y, w, h, size, strong)
	bg := uintptr(paper)
	if y < 90 {
		bg = navy
	}
	u.labels[v] = [2]uintptr{fg, bg}
	return v
}
func (u *ui) edit(page int, text string, x, y, w, h int) uintptr {
	v := u.add(page, "EDIT", text, 0x10000|0x80, 0x200, x, y, w, h, 16, false)
	sendMsg.Call(v, 0xd3, 3, u.px(7)|(u.px(7)<<16))
	return v
}
func (u *ui) button(page int, text string, x, y, w, h int, kind string, click func()) uintptr {
	v := u.add(page, "BUTTON", text, 0x10000|0xb, 0, x, y, w, h, 15, true)
	u.types[v] = kind
	u.actions[v] = click
	return v
}
func (u *ui) check(page int, text string, x, y, w int, on bool, click func()) uintptr {
	v := u.add(page, "BUTTON", text, 0x10000|3, 0, x, y, w, 26, 15, false)
	toggle(v, on)
	u.labels[v] = [2]uintptr{ink, paper}
	u.actions[v] = click
	return v
}

func (u *ui) draw(item *drawItem) {
	if u.hub != nil {
		u.hub.draw(item)
		return
	}
	bg, fg := uintptr(pale), uintptr(ink)
	h := item.child
	switch u.types[h] {
	case "primary":
		bg, fg = sea, white
	case "tab":
		if u.quality[u.preset] == h {
			bg, fg = teal, white
		}
	case "dark":
		bg, fg = navy, amber
	case "link":
		bg, fg = paper, teal
	case "delete":
		bg, fg = paper, danger
	}
	if item.state&1 != 0 {
		bg, fg = ink, white
	}
	if item.state&4 != 0 {
		bg, fg = pale, dim
	}
	user32.NewProc("FillRect").Call(item.dc, uintptr(unsafe.Pointer(&item.box)), u.brush(bg))
	gdi32.NewProc("SetBkMode").Call(item.dc, 1)
	gdi32.NewProc("SetTextColor").Call(item.dc, fg)
	prev, _, _ := gdi32.NewProc("SelectObject").Call(item.dc, u.font(15, true))
	p := utf(get(h))
	user32.NewProc("DrawTextW").Call(item.dc, uintptr(unsafe.Pointer(p)), ^uintptr(0), uintptr(unsafe.Pointer(&item.box)), 0x825)
	runtime.KeepAlive(p)
	gdi32.NewProc("SelectObject").Call(item.dc, prev)
	if item.state&0x10 != 0 {
		b := item.box
		b.l += 3
		b.r -= 3
		b.t += 3
		b.b -= 3
		user32.NewProc("DrawFocusRect").Call(item.dc, uintptr(unsafe.Pointer(&b)))
	}
}

func (u *ui) paint() {
	var s paintStruct
	dc, _, _ := user32.NewProc("BeginPaint").Call(u.hwnd, uintptr(unsafe.Pointer(&s)))
	u.paintTo(dc)
	user32.NewProc("EndPaint").Call(u.hwnd, uintptr(unsafe.Pointer(&s)))
}

func (u *ui) paintTo(dc uintptr) {
	if u.hub != nil {
		u.hub.paint(dc)
		return
	}
	fill := func(x, y, w, h int, color uintptr) {
		b := rect{int32(u.px(x)), int32(u.px(y)), int32(u.px(x + w)), int32(u.px(y + h))}
		user32.NewProc("FillRect").Call(dc, uintptr(unsafe.Pointer(&b)), u.brush(color))
	}
	fill(0, 0, winWidth, winHeight, paper)
	fill(0, 0, winWidth, 90, navy)
	fill(0, 87, winWidth, 3, mint)
	fill(32, winHeight-104, winWidth-64, 4, pale)
	if u.percent > 0 {
		fill(32, winHeight-104, (winWidth-64)*u.percent/100, 4, sea)
	}
	// Direction marker in the header, drawn at the current display scale.
	for dy := -24; dy <= 24; dy++ {
		a := dy
		if a < 0 {
			a = -a
		}
		w := 1 + ((24-a)*(24-a)*15)/576
		fill(54-w, 43+dy, w*2, 1, amber)
	}
}

// A posted message is only a wake-up. A second wake-up may arrive after
// the timer already handled the result. Never wait for work on the UI
// thread, even if a modal dialog recursively dispatches messages.
func (u *ui) drainEvents() {
	if u.hub != nil {
		for range len(u.hub.queue) {
			select {
			case f := <-u.hub.queue:
				f()
			default:
				return
			}
		}
		return
	}
	for range len(u.events) {
		select {
		case e := <-u.events:
			u.receive(e)
		default:
			return
		}
	}
}

func dispatch(hwnd, msg, wp, lp uintptr) uintptr {
	u := current
	if u != nil && u.hwnd == hwnd {
		switch msg {
		case 0x14:
			return 1
		case 0x318:
			u.paintTo(wp)
			return 0
		case 0xf:
			u.paint()
			return 0
		case 0x2b:
			if lp != 0 {
				// WM_DRAWITEM owns the source structure for this callback.
				var item drawItem
				kernel32.NewProc("RtlMoveMemory").Call(uintptr(unsafe.Pointer(&item)), lp, unsafe.Sizeof(item))
				u.draw(&item)
				return 1
			}
		case 0x138, 0x135:
			if c, ok := u.labels[lp]; ok {
				gdi32.NewProc("SetBkColor").Call(wp, c[1])
				gdi32.NewProc("SetTextColor").Call(wp, c[0])
				return u.brush(c[1])
			}
		case 0x111:
			if wp>>16 == 0 && (!u.busy || u.hub != nil && lp == u.hub.cancelButton) {
				if action := u.actions[lp]; action != nil {
					action()
				}
			}
			return 0
		case wmEvent:
			u.drainEvents()
			return 0
		case wmTimer:
			if wp == workTimer && u.waitingForResult() {
				u.drainEvents()
				return 0
			}
		case 0x10:
			if !u.busy {
				user32.NewProc("DestroyWindow").Call(hwnd)
			}
			return 0
		case 2:
			if !u.demo {
				user32.NewProc("PostQuitMessage").Call(0)
			}
			return 0
		}
	}
	v, _, _ := user32.NewProc("DefWindowProcW").Call(hwnd, msg, wp, lp)
	return v
}

func (u *ui) window() {
	current = u
	user32.NewProc("SetProcessDPIAware").Call()
	dc, _, _ := user32.NewProc("GetDC").Call(0)
	dpi, _, _ := gdi32.NewProc("GetDeviceCaps").Call(dc, 88)
	user32.NewProc("ReleaseDC").Call(0, dc)
	var work rect
	user32.NewProc("SystemParametersInfoW").Call(48, 0, uintptr(unsafe.Pointer(&work)), 0)
	width, height := int(work.r-work.l), int(work.b-work.t)
	if width < 400 || height < 400 {
		width, height = 1280, 720
	}
	ww, wh := winWidth, winHeight
	if u.hub != nil {
		ww, wh = hubW, hubH
	}
	u.dpi = min(max(96, int(dpi)), (width-30)*96/ww, (height-60)*96/wh)
	u.instance, _, _ = kernel32.NewProc("GetModuleHandleW").Call(0)
	cursor, _, _ := user32.NewProc("LoadCursorW").Call(0, 32512)
	icon, _, _ := user32.NewProc("LoadIconW").Call(u.instance, 1)
	c := winClass{style: 3, procedure: mainProc, instance: u.instance, name: windowClass, cursor: cursor, icon: icon}
	if a, _, e := user32.NewProc("RegisterClassW").Call(uintptr(unsafe.Pointer(&c))); a == 0 && e != syscall.Errno(1410) {
		panic(e)
	}
	const style = 0xca0000 | 0x02000000
	r := rect{0, 0, int32(u.px(ww)), int32(u.px(wh))}
	user32.NewProc("AdjustWindowRectEx").Call(uintptr(unsafe.Pointer(&r)), style, 0, 0)
	w, h := int(r.r-r.l), int(r.b-r.t)
	title := utf("Spire Light   ·   KOTOR I")
	hwnd, _, e := createWin.Call(0, uintptr(unsafe.Pointer(windowClass)), uintptr(unsafe.Pointer(title)), style, uintptr(int(work.l)+(width-w)/2), uintptr(int(work.t)+(height-h)/2), uintptr(w), uintptr(h), 0, 0, u.instance, 0)
	runtime.KeepAlive(title)
	if hwnd == 0 {
		panic(e)
	}
	u.hwnd = hwnd
	if u.hub != nil {
		u.hub.layout()
		u.hub.show(u.page)
	} else {
		u.layout()
		u.switchPage(u.page)
	}
	visible(hwnd, true)
	user32.NewProc("UpdateWindow").Call(hwnd)
}

// Keep uintptr(unsafe.Pointer(...)) directly inside each syscall Call.
// Dispatch can re-enter Go and move a goroutine stack. A helper returning
// uintptr hides the live pointer from the compiler during that callback.
func (u *ui) loop() {
	var msg message
	for {
		r, _, _ := user32.NewProc("GetMessageW").Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		if msg.id == 0x100 && msg.wp == 0x1b {
			if u.hub != nil && u.page != 0 && !u.busy {
				u.hub.show(0)
			} else if !u.busy && u.page == 1 {
				u.switchPage(0)
			} else {
				postMsg.Call(u.hwnd, 0x10, 0, 0)
			}
			continue
		}
		if msg.window == u.hwnd && (msg.id == wmEvent || msg.id == wmTimer && msg.wp == workTimer) {
			user32.NewProc("DispatchMessageW").Call(uintptr(unsafe.Pointer(&msg)))
			continue
		}
		if dialog, _, _ := user32.NewProc("IsDialogMessageW").Call(u.hwnd, uintptr(unsafe.Pointer(&msg))); dialog == 0 {
			user32.NewProc("TranslateMessage").Call(uintptr(unsafe.Pointer(&msg)))
			user32.NewProc("DispatchMessageW").Call(uintptr(unsafe.Pointer(&msg)))
		}
	}
	for _, v := range u.brushes {
		deleteObject.Call(v)
	}
	for _, v := range u.fonts {
		deleteObject.Call(v)
	}
}
