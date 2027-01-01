package green

import (
	"crypto/sha256"
	"image"
	"image/draw"
	"strings"
)

// Sequence checks a moving view. A paused or deliberately repeated still
// (e.g. a material comparison) must not use this check.
type Sequence struct {
	elapsed int
	states  map[string]bool
	images  map[[sha256.Size]byte]bool
	scratch *image.RGBA
}

// Add accepts independent simulation states and decoded frames only.
// Compare pixels so a different compression level does not hide a duplicate.
func (s *Sequence) Add(hash string, elapsed int, img image.RGBA64Image) bool {
	hash = strings.ToLower(hash)
	if elapsed <= s.elapsed || hash == "" || s.states[hash] || img == nil || img.Bounds().Empty() {
		return false
	}
	bounds := img.Bounds()
	rgba, ok := img.(*image.RGBA)
	if !ok || rgba.Stride != bounds.Dx()*4 || len(rgba.Pix) != rgba.Stride*bounds.Dy() {
		if s.scratch == nil || s.scratch.Bounds().Size() != bounds.Size() {
			s.scratch = image.NewRGBA(image.Rectangle{Max: bounds.Size()})
		}
		rgba = s.scratch
		draw.Draw(rgba, rgba.Bounds(), img, bounds.Min, draw.Src)
	}
	id := sha256.Sum256(rgba.Pix)
	if s.images[id] {
		return false
	}
	if s.states == nil {
		s.states = make(map[string]bool)
		s.images = make(map[[sha256.Size]byte]bool)
	}
	s.elapsed, s.states[hash], s.images[id] = elapsed, true, true
	return true
}
