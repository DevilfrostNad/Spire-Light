package main

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"testing"
)

func TestBaySeamWithoutCyan(t *testing.T) {
	for _, w := range []int{1280, 1920} {
		img := image.NewRGBA(image.Rect(0, 0, w, w*9/16))
		draw.Draw(img, img.Bounds(), image.Black, image.Point{}, draw.Src)
		draw.Draw(img, image.Rect(0, 582*w/1920, w, img.Bounds().Dy()), image.NewUniform(color.Gray{Y: 87}), image.Point{}, draw.Src)
		if n, gap := bayStats(img); n != 0 || gap != 87 {
			t.Fatal(w, n, gap)
		}
		// Strict blue, green and blue-minus-red thresholds. The HUD is outside the ROI.
		for i, p := range []color.RGBA{{50, 91, 161, 255}, {51, 91, 161, 255}, {49, 90, 161, 255}, {49, 91, 160, 255}} {
			img.SetRGBA(700*w/1920+i, 650*w/1920, p)
		}
		img.SetRGBA(0, 0, color.RGBA{0, 255, 255, 255})
		if n, gap := bayStats(img); n != 1 || gap != 87 {
			t.Fatal(w, n, gap)
		}
	}
}

func TestBayIncomplete(t *testing.T) {
	var out bytes.Buffer
	if err := compareBay(&out, t.TempDir(), t.TempDir()); err == nil || out.Len() != 0 {
		t.Fatal("missing inputs")
	}
}
