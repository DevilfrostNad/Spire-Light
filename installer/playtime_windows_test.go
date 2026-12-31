package main

import (
	"runtime"
	"syscall"
	"testing"
	"unsafe"
)

// Use a hidden parent and stop at selection: never modify the desktop
// clipboard or invoke Steam on a developer's computer.
func TestSteamCommandEdit(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	const root = `C:\Users\Игрок 🌙\Локальные данные\Игры для Windows\SpireLight`
	const want = `"` + root + `\App\Spire Light.exe" --steam-k1 %command%`
	h := newHub(session{root: root}, true)
	h.dpi = 96
	h.instance, _, _ = kernel32.NewProc("GetModuleHandleW").Call(0)
	class := utf("STATIC")
	host, _, err := createWin.Call(0, uintptr(unsafe.Pointer(class)), 0, 0x80000000, 0, 0, hubW, hubH, 0, 0, h.instance, 0)
	runtime.KeepAlive(class)
	if host == 0 {
		t.Skipf("cannot create hidden parent: %v", err)
	}
	h.hwnd = host
	defer func() {
		user32.NewProc("DestroyWindow").Call(host)
		for _, f := range h.fonts {
			deleteObject.Call(f)
		}
	}()
	h.playtimePage()
	edit := utf("EDIT")
	field, _, _ := user32.NewProc("FindWindowExW").Call(host, 0, uintptr(unsafe.Pointer(edit)), 0)
	runtime.KeepAlive(edit)
	if field == 0 || get(field) != want {
		t.Fatalf("wrong Steam command in EDIT: %q", get(field))
	}
	style, _, _ := user32.NewProc("GetWindowLongW").Call(field, ^uintptr(15)) // GWL_STYLE
	if style&0x800 == 0 || style&0x80 == 0 {
		t.Fatal("command must be read-only and horizontally scrollable")
	}
	if selectSteamCommand(field, want+" altered") || !selectSteamCommand(field, want) {
		t.Fatal("selection must require the original command")
	}
	selection, _, _ := sendMsg.Call(field, 0xb0, 0, 0) // EM_GETSEL
	encoded, err := syscall.UTF16FromString(want)
	if err != nil || selection != uintptr(len(encoded)-1)<<16 {
		t.Fatalf("selection does not span the entire UTF-16 command: %#x", selection)
	}
}
