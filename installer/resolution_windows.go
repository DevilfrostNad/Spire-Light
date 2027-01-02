package main

import (
	"fmt"
	"runtime"
	"slices"
	"strings"
	"unsafe"
)

type displayPixels struct{ width, height uint32 }

// KJK display.rs WINDOWS, largest first. The desktop itself is a separate
// borderless choice. Windows never enters exclusive fullscreen in KJK.
var kjkWindows = [...]displayPixels{
	{3840, 2160}, {3440, 1440}, {2560, 1600}, {2560, 1440}, {2560, 1080},
	{1920, 1200}, {1920, 1080}, {1680, 1050}, {1600, 1200}, {1600, 900},
	{1440, 900}, {1366, 768}, {1280, 960}, {1280, 800}, {1280, 720}, {1024, 768},
}

func (p displayPixels) size() string { return fmt.Sprintf("%dx%d", p.width, p.height) }

// DEVMODEW, including the 16-byte display union and the unused printer fields.
type displayModeW struct {
	_                          [32]uint16
	spec, driver, size, extra  uint16
	fields                     uint32
	_                          [16]byte
	_                          [5]uint16
	_                          [32]uint16
	_                          uint16
	bits, width, height, flags uint32
	_                          [9]uint32
}

// EnumDisplaySettingsW returns physical pixels even on a scaled desktop.
// Read the primary display at menu open. Never request a desktop mode change.
func displayModes() (displayPixels, map[displayPixels]bool) {
	enum := user32.NewProc("EnumDisplaySettingsW")
	read := func(index uint32) (displayModeW, bool) {
		var mode displayModeW
		mode.size = uint16(unsafe.Sizeof(mode))
		ok, _, _ := enum.Call(0, uintptr(index), uintptr(unsafe.Pointer(&mode)))
		return mode, ok != 0
	}
	now, ok := read(^uint32(0)) // ENUM_CURRENT_SETTINGS
	if !ok || now.width == 0 || now.height == 0 {
		return displayPixels{}, nil
	}
	available := map[displayPixels]bool{}
	for i := uint32(0); ; i++ {
		mode, ok := read(i)
		if !ok {
			break
		}
		if mode.bits >= 24 && mode.flags&2 == 0 { // skip interlaced modes
			available[displayPixels{mode.width, mode.height}] = true
		}
	}
	return displayPixels{now.width, now.height}, available
}

type resolutionChoice struct{ mode, size string }

func resolutionChoices(screen displayPixels, available map[displayPixels]bool) []resolutionChoice {
	choices := []resolutionChoice{{"window", ""}}
	if screen.width == 0 || screen.height == 0 {
		return choices
	}
	choices = append(choices, resolutionChoice{"borderless", ""})
	for _, p := range kjkWindows {
		// display.rs fits_window leaves room for the title bar.
		if available[p] && p.width <= screen.width && p.height < screen.height {
			choices = append(choices, resolutionChoice{"window", p.size()})
		}
	}
	return choices
}

func (s session) resolution() resolutionChoice {
	mode := fallback(s.settings["display.mode"], "window")
	if mode == "fullscreen" {
		mode = "borderless"
	}
	return resolutionChoice{mode, s.settings["display.size"]}
}

func (c resolutionChoice) label(screen displayPixels) string {
	switch c.mode {
	case "window":
		if c.size == "" {
			return "Окно · Авто"
		}
		for _, p := range kjkWindows {
			if p.size() == c.size {
				return "Окно · " + strings.Replace(c.size, "x", "×", 1)
			}
		}
	case "borderless":
		if screen.width != 0 && screen.height != 0 {
			return fmt.Sprintf("Без рамки · %d×%d", screen.width, screen.height)
		}
		return "Без рамки"
	}
	return "Задано в KJK"
}

// Borderless has no explicit size. Match the primary desktop in the
// offscreen benchmark only. Leave custom KJK sizes and Auto unchanged.
func (c resolutionChoice) measuredSize(screen displayPixels) string {
	if c.mode == "borderless" && c.size == "" && screen.width > 0 && screen.height > 0 {
		return screen.size()
	}
	return c.size
}

func (c resolutionChoice) apply(s *session) {
	s.settings["display.mode"] = c.mode
	s.settings["display.size"] = c.size
}

// TrackPopupMenuEx returns a one-based command ID or zero on cancellation.
// An unknown mode or a hand-sized window stays intact until confirmed.
func pickedResolution(choices []resolutionChoice, current int, id uintptr, confirm func(resolutionChoice) bool) (resolutionChoice, bool) {
	if id == 0 || id > uintptr(len(choices)) || int(id)-1 == current {
		return resolutionChoice{}, false
	}
	choice := choices[id-1]
	return choice, current >= 0 || confirm(choice)
}

func (h *hub) chooseResolution() {
	screen, available := displayModes()
	choices := resolutionChoices(screen, available)
	current := slices.Index(choices, h.s.resolution())
	var anchor rect
	ok, _, _ := user32.NewProc("GetWindowRect").Call(h.fields["resolution"], uintptr(unsafe.Pointer(&anchor)))
	if ok == 0 || available == nil {
		h.message("Не удалось получить режимы экрана Windows")
		return
	}
	menu, _, _ := user32.NewProc("CreatePopupMenu").Call()
	if menu == 0 {
		h.message("Не удалось открыть список разрешений")
		return
	}
	defer user32.NewProc("DestroyMenu").Call(menu)
	appendItem := user32.NewProc("AppendMenuW")
	for i, choice := range choices {
		var flags uintptr
		if i == current {
			flags = 8 // MF_CHECKED
		}
		caption := utf(choice.label(screen))
		ok, _, _ := appendItem.Call(menu, flags, uintptr(i+1), uintptr(unsafe.Pointer(caption)))
		runtime.KeepAlive(caption)
		if ok == 0 {
			h.message("Не удалось открыть список разрешений")
			return
		}
	}
	const returnCommand = 0x100 | 0x80 // TPM_RETURNCMD | TPM_NONOTIFY
	id, _, _ := user32.NewProc("TrackPopupMenuEx").Call(menu, returnCommand, uintptr(anchor.l), uintptr(anchor.b), h.hwnd, 0)
	choice, changed := pickedResolution(choices, current, id, func(c resolutionChoice) bool {
		return alert(h.hwnd, "В KJK задан другой режим экрана. Заменить его на «"+c.label(screen)+"»?", 0x124)
	})
	if changed {
		h.change(choice.apply)
		h.clearMeasurement()
	}
}
