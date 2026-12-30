package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
)

// The application's four-point compass star. Curved edges and an optically
// heavier core at taskbar sizes keep the narrow points legible.
func star(size int) data {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	const samples = 6
	exponent := 0.66
	if size <= 24 {
		exponent = .8
	}
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			var r, g, b, n int
			for j := 0; j < samples; j++ {
				for i := 0; i < samples; i++ {
					u := (float64(x*samples+i)+.5)*2/float64(size*samples) - 1
					v := (float64(y*samples+j)+.5)*2/float64(size*samples) - 1
					dx, dy := math.Abs(u), math.Abs(v)
					if math.Hypot(max(0, dx-.58), max(0, dy-.58)) > .38 {
						continue
					}
					n++
					switch {
					case math.Pow(dx/.74, exponent)+math.Pow(dy/.9, exponent) > 1:
						tone := int(12 * (1 - v) / 2)
						r += 14 + tone
						g += 28 + tone
						b += 45 + tone
					case u*v < 0:
						r += 255
						g += 226
						b += 151
					default:
						r += 242
						g += 172
						b += 60
					}
				}
			}
			if n > 0 {
				img.SetNRGBA(x, y, color.NRGBA{uint8(r / n), uint8(g / n), uint8(b / n), uint8(n * 255 / (samples * samples))})
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		panic(err)
	}
	return buf.Bytes()
}
