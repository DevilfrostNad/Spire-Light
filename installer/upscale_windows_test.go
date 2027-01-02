package main

import (
	"maps"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"unsafe"
)

func TestUpscaleSelection(t *testing.T) {
	for _, path := range []string{`C:\Моды\Upscale+`, `C:\Пакеты\Upscale+.zip`} {
		t.Run(path, func(t *testing.T) {
			in := map[string]string{"carth": "v2.zip", "party": "party", "jc": "soldiers", "trask": "k1cp", "dorak": "dorak"}
			want := maps.Clone(in)
			unexpected := func(string) bool { t.Fatal("unexpected confirmation"); return false }
			assign := func(key, value string) { in[key] = value }
			applyUpscale(in, path, unexpected, assign)
			for _, key := range []string{"redrob", "citizens", "gear"} {
				want[key] = path
			}
			if !maps.Equal(in, want) {
				t.Fatal(in)
			}
			// Choosing the same source again, including a change of case, is harmless.
			in["gear"] = strings.ToUpper(path)
			applyUpscale(in, path, unexpected, assign)
			assign("gear", "other.zip")
			want["gear"] = "other.zip"
			if !maps.Equal(in, want) {
				t.Fatal(in)
			}
		})
	}
}

func TestUpscaleReplacement(t *testing.T) {
	const selected = `C:\Моды\Все.zip`
	in := map[string]string{"gear": "armor", "citizens": "city.zip", "party": "keep.zip"}
	before := maps.Clone(in)
	assign := func(key, value string) { in[key] = value }
	requests := 0
	confirm := func(msg string) bool {
		requests++
		for _, label := range []string{"Броня, оружие, дроиды", "armor", "Жители планет", "city.zip", selected} {
			if !strings.Contains(msg, label) {
				t.Fatal(msg)
			}
		}
		if !maps.Equal(before, in) || strings.Contains(msg, "keep.zip") {
			t.Fatal("unrelated field or changes before confirmation", in)
		}
		return requests == 2
	}
	applyUpscale(in, "", confirm, assign)
	applyUpscale(in, selected, confirm, assign)
	if requests != 1 || !maps.Equal(in, before) {
		t.Fatal("cancel must keep all rows", in)
	}
	applyUpscale(in, selected, confirm, assign)
	if requests != 2 || !maps.Equal(in, map[string]string{"gear": selected, "redrob": selected, "citizens": selected, "party": "keep.zip"}) {
		t.Fatal("confirmation must update all three rows", in)
	}
}

// Measure the actual Segoe UI fonts in a memory DC without creating windows.
func TestUpscaleRowDPI(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	dc, _, _ := gdi32.NewProc("CreateCompatibleDC").Call(0)
	if dc == 0 {
		t.Fatal("CreateCompatibleDC")
	}
	defer gdi32.NewProc("DeleteDC").Call(dc)
	selectObject := gdi32.NewProc("SelectObject")
	measure := gdi32.NewProc("GetTextExtentPoint32W")
	for _, dpi := range []int{96, 120} {
		u := newUI()
		u.dpi = dpi
		for _, c := range []struct {
			text        string
			width, size int
			bold        bool
		}{
			{upscaleFolder, upscaleFolderWidth, 15, true}, {upscaleZip, upscaleZipWidth, 15, true},
			{upscaleFolder, upscaleFolderWidth, 14, true}, {upscaleZip, upscaleZipWidth, 14, true},
			{upscaleHint, upscaleHintWidth, 14, false},
		} {
			font := u.font(c.size, c.bold)
			prev, _, _ := selectObject.Call(dc, font)
			text, _ := syscall.UTF16FromString(c.text)
			var size [2]int32
			ok, _, _ := measure.Call(dc, uintptr(unsafe.Pointer(&text[0])), uintptr(len(text)-1), uintptr(unsafe.Pointer(&size)))
			selectObject.Call(dc, prev)
			if font == 0 || prev == 0 || ok == 0 || size[0] > int32(u.px(c.width-4)) || size[1] > int32(u.px(32)) {
				t.Errorf("%d DPI %q measured %v in %dx%d", dpi, c.text, size, u.px(c.width), u.px(32))
			}
		}
		for _, font := range u.fonts {
			deleteObject.Call(font)
		}
	}
}
