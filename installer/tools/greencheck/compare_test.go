package main

import (
	"image"
	"image/color"
	"slices"
	"testing"
)

func TestSurroundingTexture(t *testing.T) {
	b := image.Rect(0, 0, 96, 72)
	a, other := image.NewRGBA(b), image.NewRGBA(b)
	p, shift := image.Pt(50, 43), image.Pt(-5, 7)
	for y := 0; y < 72; y++ {
		for x := 0; x < 96; x++ {
			v := uint8(x*x + 97*y + 3*x*y)
			c := color.RGBA{v, v, v, 255}
			a.SetRGBA(x, y, c)
			other.SetRGBA(x+shift.X, y+shift.Y, c)
		}
	}
	a.SetRGBA(p.X, p.Y, color.RGBA{12, 222, 22, 255})
	other.SetRGBA(p.X+shift.X, p.Y+shift.Y, color.RGBA{130, 154, 136, 255})
	m, ok := align(a, other, p)
	if !ok || m.shift != shift || m.before == 0 || m.after != 0 {
		t.Fatal(m)
	}
	rows, flagged, err := comparePoints("glass", a, other, 1, 8)
	if err != nil || !flagged || len(rows) != 1 || !slices.Equal(rows[0][:9], []string{"glass", "1", "0", "true", "sample", "50", "43", "-5", "7"}) || !slices.Equal(rows[0][10:], []string{"0.00", "154", "18"}) {
		t.Fatal(rows, err)
	}
	rows, flagged, err = comparePoints("glass", other, a, 1, 8)
	if err != nil || !flagged || len(rows) != 1 || len(rows[0]) != 13 || rows[0][4] != "none" {
		t.Fatal(rows, err)
	}
}

func TestSparsePointLimits(t *testing.T) {
	a := image.NewRGBA(image.Rect(0, 0, 80, 64))
	b := image.NewRGBA(a.Bounds())
	if m, ok := align(a, b, image.Pt(30, 30)); !ok || m.shift != (image.Point{}) {
		t.Fatal(m)
	}
	if _, ok := align(a, b, image.Pt(30, 16)); ok {
		t.Fatal("border")
	}
	if _, _, err := comparePoints("fight", a, image.NewRGBA(image.Rect(0, 0, 81, 64)), 1, 8); err == nil {
		t.Fatal("mixed sizes")
	}
	g := color.RGBA{0, 255, 0, 255}
	a.SetRGBA(0, 0, g)
	a.SetRGBA(1, 63, g)
	rows, flagged, err := comparePoints("fight", a, b, 2, 8)
	if err != nil || flagged || len(rows) != 1 || len(rows[0]) != 13 || rows[0][4] != "border" {
		t.Fatal(rows, err)
	}
	for i := 0; i < maxPoints; i++ {
		a.SetRGBA(i, 30, g)
	}
	if _, _, err := comparePoints("fight", a, b, 1, 8); err == nil {
		t.Fatal("dense capture")
	}
}
