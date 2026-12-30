package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestProjectionAndContrast(t *testing.T) {
	if p := project(700, 400, 135, 1280); p != image.Pt(700, 400) {
		t.Fatal(p)
	}
	for _, width := range []int{1280, 1920} {
		for yaw := 135; yaw >= 125; yaw-- {
			img := image.NewGray(image.Rect(0, 0, width, width*9/16))
			if jump(img, yaw) != 0 {
				t.Fatal("flat image")
			}
			for x := 616; x < 802; x++ {
				p := project(x, int(math.RoundToEven(763-0.521*float64(x)))+7, yaw, width)
				if !p.In(img.Bounds()) {
					t.Fatal(p)
				}
				img.SetGray(p.X, p.Y, color.Gray{Y: 25})
			}
			if got := jump(img, yaw); math.Abs(got-25) > 1e-6 {
				t.Fatal(width, yaw, got)
			}
		}
	}
}

func TestRefuseIncompleteOrUnscaledSequence(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "sand.png")
	save := func(w, h int) {
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, image.NewGray(image.Rect(0, 0, w, h))); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}
	save(300, 200)
	if _, err := load(path); err == nil {
		t.Fatal("unexpected dimensions accepted")
	}
	save(1280, 720)
	var out bytes.Buffer
	if err := compare(&out, root, root); err == nil || out.Len() != 0 {
		t.Fatal("incomplete sequence")
	}
}
