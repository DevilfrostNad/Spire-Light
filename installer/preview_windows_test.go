package main

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"spirelight/community"
	"spirelight/discover"
	"spirelight/feed"
	"spirelight/steamcheck"
	"spirelight/translation"
	"syscall"
	"testing"
	"unsafe"
)

// TestInstallerPreview runs only on an explicitly configured Windows runner.
// demoWindow supplies synthetic paths. Neither the desktop nor unrelated
// windows are a source of pixels. PrintWindow paints the app into a memory DC.
func TestInstallerPreview(t *testing.T) {
	dir := os.Getenv("SPIRE_PREVIEW_DIR")
	if dir == "" {
		t.Skip("set SPIRE_PREVIEW_DIR on a Windows desktop to preview the installer")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Skipf("cannot create preview directory: %v", err)
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var skipped bool
	for page, name := range []string{"main.png", "models.png", "launcher.png", "graphics.png", "combat.png", "addons.png", "ru.png", "lighting.png", "test.png", "updates.png", "packs.png", "catalog.png", "downloads.png", "nexus.png", "restoration.png", "portraits.png", "playtime.png", "detail.png", "effects.png", "scaling.png", "colour.png", "rays.png", "movement.png", "photo.png", "movement-combined.png", "photo-combined.png", "photo-scaled.png", "photo-remapped.png"} {
		if err := previewInstallerPage(page, filepath.Join(dir, name)); err != nil {
			t.Logf("skipping %s: %v", name, err)
			skipped = true
		}
	}
	if skipped {
		t.Skip("the Windows runner could not render both installer pages, see previous messages")
	}
}

// A service runner may deny window creation. Preserve any non-Win32
// programming panic so a broken GUI cannot masquerade as an unavailable CI.
func makePreviewWindow(page int) (hwnd uintptr, err error) {
	defer func() {
		if failure := recover(); failure != nil {
			if status, ok := failure.(syscall.Errno); ok {
				err = fmt.Errorf("cannot create preview window: %w", status)
				return
			}
			panic(failure)
		}
	}()
	if page < 2 {
		return demoWindow(page), nil
	}
	s := session{root: `C:\Users\Player\AppData\Local\SpireLight`, base: installation{options: options{K1: `D:\SteamLibrary\steamapps\common\swkotor`}, Enhanced: true}, p: preferences{Ship: true, Haze: true, Geometry: true, AutoCheck: true, Preset: "balanced"}, settings: discover.Settings("balanced")}
	// Keep the previous engine previews and exercise the extra dev.2 controls.
	switch page {
	case photos + 3, photos + 4, photos + 5, photos + 6:
		s.edgeSupport, s.lensSupport, s.speechSupport = true, true, true
		s.p.Motion.Speech = true
		s.settings["display.msaa"] = "taa"
		switch page {
		case photos + 3:
			page = movement + 2
		case photos + 4:
			page = photos + 2
		case photos + 5:
			s.settings["display.msaa"] = "fsr_native"
			page = photos + 2
		case photos + 6:
			s.settings["key.forward"] = "KeyF"
			s.settings["key.jump"] = "Enter"
			s.settings["key.photo_mode"] = "F6"
			page = photos + 2
		}
	}
	s.settings["game.combat_mode"] = classic
	s.setPortraits(true)
	if page-2 == detail {
		s.p.Detail = modelDetail{People: true, Armor: true, Weapons: true, Droids: true}
	}
	h := newHub(s, true)
	// Render deterministic examples. This test never uses Steam or HTTP.
	h.versions = updateReport{scanned: true, app: feed.Release{Version: version}, engine: feed.Release{Version: kjkVersion},
		games:    [2]steamcheck.Result{{Steam: true, Build: "4143502", Latest: "4143502", Branch: "public"}, {Steam: true, Build: "817494", Latest: "817494", Branch: "public"}},
		packages: map[string]community.Release{"jc": {Version: "1.4.0"}, "hills": {Version: "1.0.0"}, "panels": {Version: "1.0.0"}},
		ru:       translation.Release{Version: "1.0", Changelog: "1.1", Size: 3017559956, SHA256: "example"}}
	h.gpu = "AMD Radeon Graphics"
	h.page = page - 2
	h.window()
	return h.hwnd, nil
}

func previewInstallerPage(page int, path string) error {
	user := syscall.NewLazyDLL("user32.dll")
	gdi := syscall.NewLazyDLL("gdi32.dll")
	threadID, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetCurrentThreadId").Call()
	hwnd, err := makePreviewWindow(page)
	if err != nil {
		return err
	}
	if hwnd == 0 {
		return fmt.Errorf("demoWindow(%d) returned no window", page)
	}
	var pid uint32
	owner, _, _ := user.NewProc("GetWindowThreadProcessId").Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid != uint32(os.Getpid()) || owner != threadID {
		return fmt.Errorf("refusing a window outside the preview thread")
	}
	defer user.NewProc("DestroyWindow").Call(hwnd)

	type rect struct{ left, top, right, bottom int32 }
	var r rect
	if ok, _, err := user.NewProc("GetWindowRect").Call(hwnd, uintptr(unsafe.Pointer(&r))); ok == 0 {
		return fmt.Errorf("GetWindowRect: %v", err)
	}
	width, height := int(r.right-r.left), int(r.bottom-r.top)
	if width < 100 || height < 100 || width > 4096 || height > 4096 {
		return fmt.Errorf("unexpected window size %d x %d", width, height)
	}
	dc, _, err := gdi.NewProc("CreateCompatibleDC").Call(0)
	if dc == 0 {
		return fmt.Errorf("CreateCompatibleDC: %v", err)
	}
	defer gdi.NewProc("DeleteDC").Call(dc)
	// BITMAPINFOHEADER for a top-down DIB containing 32-bit BGRX pixels.
	header := struct {
		size                        uint32
		width, height               int32
		planes, bpp                 uint16
		compression, imageSize      uint32
		xPels, yPels                int32
		colorsUsed, colorsImportant uint32
	}{size: 40, width: int32(width), height: -int32(height), planes: 1, bpp: 32}
	var bits unsafe.Pointer
	bitmap, _, err := gdi.NewProc("CreateDIBSection").Call(dc, uintptr(unsafe.Pointer(&header)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bitmap == 0 {
		return fmt.Errorf("CreateDIBSection: %v", err)
	}
	defer gdi.NewProc("DeleteObject").Call(bitmap)
	if bits == nil {
		return fmt.Errorf("empty bitmap buffer")
	}
	selectObject := gdi.NewProc("SelectObject")
	old, _, err := selectObject.Call(dc, bitmap)
	if old == 0 || old == ^uintptr(0) {
		return fmt.Errorf("SelectObject: %v", err)
	}
	defer selectObject.Call(dc, old)

	// Request synchronous painting, including all controls and the frame.
	const redraw = 0x1 | 0x4 | 0x80 | 0x100 | 0x400
	user.NewProc("RedrawWindow").Call(hwnd, 0, 0, redraw)
	src := unsafe.Slice((*byte)(bits), width*height*4)
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	printWindow := user.NewProc("PrintWindow")
	for _, flag := range []uintptr{2, 0} { // PW_RENDERFULLCONTENT, then standard WM_PRINT
		clear(src)
		if ok, _, _ := printWindow.Call(hwnd, dc, flag); ok == 0 {
			continue
		}
		gdi.NewProc("GdiFlush").Call()
		for i := 0; i < len(src); i += 4 {
			dst.Pix[i], dst.Pix[i+1], dst.Pix[i+2], dst.Pix[i+3] = src[i+2], src[i+1], src[i], 255
		}
		// A non-interactive worker can return a title bar over a blank surface.
		if !previewHasContent(dst) {
			continue
		}
		out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if err != nil {
			return err
		}
		encodeErr := png.Encode(out, dst)
		closeErr := out.Close()
		if encodeErr != nil || closeErr != nil {
			os.Remove(path)
			return fmt.Errorf("saving preview: encode=%v close=%v", encodeErr, closeErr)
		}
		return nil
	}
	return fmt.Errorf("PrintWindow failed or returned a blank view on this desktop")
}

func previewHasContent(img *image.RGBA) bool {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	first := img.RGBAAt(w/8, h/5)
	n := 0
	for y := h / 5; y < 9*h/10; y++ {
		for x := w / 8; x < 7*w/8; x++ {
			if img.RGBAAt(x, y) != first {
				n++
				if n > w*h/1000 {
					return true
				}
			}
		}
	}
	return false
}
