package green

import (
	"image"
	"image/color"
	"testing"
)

func TestMovingSequence(t *testing.T) {
	var s Sequence
	a := image.NewRGBA(image.Rect(0, 0, 3, 2))
	b := image.NewNRGBA(image.Rect(1, 1, 4, 3))
	a.Set(0, 1, color.White)
	b.Set(1, 2, color.White)
	if s.Add("ab", 0, a) || !s.Add("ab", 1, a) || s.Add("cd", 2, b) {
		t.Fatal("clock or matching decoded pixels")
	}
	b.Set(1, 2, color.Black)
	if s.Add("cd", 1, b) || s.Add("AB", 2, b) || !s.Add("cd", 2, b) || s.Add("ef", 3, a) {
		t.Fatal("time, simulation identity or non-adjacent duplicate")
	}
	part := image.NewRGBA(image.Rect(0, 0, 10, 10)).SubImage(image.Rect(4, 4, 7, 6)).(*image.RGBA)
	part.Set(4, 5, color.White)
	if s.Add("ef", 3, part) {
		t.Fatal("stride changed identity")
	}
	part.Set(6, 5, color.White)
	if !s.Add("ef", 3, part) {
		t.Fatal("new capture")
	}
}
