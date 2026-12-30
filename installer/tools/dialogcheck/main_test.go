package main

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"
)

func TestLumaAndCaption(t *testing.T) {
	for _, h := range []int{720, 1080} {
		img := image.NewRGBA(image.Rect(0, 0, h*16/9, h))
		r := image.Rect(10, 10, 20, 20)
		for y := 10 * h / 720; y < 20*h/720; y++ {
			for x := 10 * h / 720; x < 20*h/720; x++ {
				img.SetRGBA(x, y, color.RGBA{128, 128, 128, 255})
			}
		}
		if l := average(img, r); l < 127.99 || l > 128.01 {
			t.Fatal(h, l)
		}
		hash, count := bar(img)
		if count != 0 {
			t.Fatal(count)
		}
		for _, dy := range []int{-1, 0} {
			img.SetRGBA(3, 570*h/720+dy, color.RGBA{0, 180, 255, 255})
			now, n := bar(img)
			if (now == hash) != (dy < 0) || n != dy+1 {
				t.Fatal(h, dy, n)
			}
		}
	}
}
func TestWrongSettingsOrMissing(t *testing.T) {
	dir := t.TempDir()
	if _, err := compare(dir); err == nil {
		t.Fatal("empty run accepted")
	}
	data := []byte(`{"display.dark_room_light":"0.35","display.bloom":"1.00","display.tonemap":"agx","display.exposure_bias":"0.0","display.lighting":"enhanced","display.msaa":"taa","display.pbr":"true"}`)
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{"base", "ev", "aces", "nobloom", "unexpected"} {
		if verify(dir, v) == nil {
			t.Fatal(v)
		}
	}
	for _, v := range []string{"lamp", "lamprepeat"} {
		if err := verify(dir, v); err != nil {
			t.Fatal(err)
		}
	}
}
