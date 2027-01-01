// Package green shares the Endar Spire smoke sequence and detector between the launcher and greencheck.
package green

import (
	"fmt"
	"image"
	"strings"
)

const Frames = 32
const FirstTick = 375

// Do not freeze animation here. The following tick needs a running clock.
// The first dump precedes the screenshot. KJK waits for pending pipelines
// before taking a screenshot but can otherwise dump a half-ready scene.
func Script() string { return script(true) }

// Accept previously recorded runs only with the full original command
// sequence. The same per-frame readiness checks still apply.
func LegacyScript() string { return script(false) }

func script(wait bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "wait world; tick %d; wait 30f; camera 21.35 20.25 0.08 13 -4 38; wait 36f; ", FirstTick)
	if wait {
		b.WriteString("await /pipelines/waiting == 0 15s; ")
	}
	for i := range Frames {
		if i > 0 {
			fmt.Fprintf(&b, "tick %d; ", FirstTick+8*i)
		}
		if i >= 8 {
			yaw := 13 + 2*min(i-8, Frames-1-i)
			fmt.Fprintf(&b, "camera 21.35 20.25 0.08 %d -4 38; ", yaw)
		}
		fmt.Fprintf(&b, "wait 10f; dump p%d; screenshot p%d; ", i, i)
	}
	b.WriteString("quit")
	return b.String()
}

type Counts struct {
	Size, Tile    image.Point
	Green, Paired int
}

// A damaged patch of glass may have only a handful of green pixels
// beside flecks of magenta. Count both within one small area, excluding
// the same minimap rectangle as the original frame-wide test.
func Scan(img image.RGBA64Image, keep func(image.Point)) Counts {
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	// Exclude the minimap corner. Round each scaled edge up.
	left, top := (181*w+1279)/1280, (154*h+719)/720
	out := Counts{Size: bounds.Size()}
	const edge = 32
	cols := (w + edge - 1) / edge
	type tile struct{ green, magenta int }
	tiles := make([]tile, cols*((h+edge-1)/edge))
	for y := 0; y < h; y++ {
		from := 0
		if y < top {
			from = left
		}
		for x := from; x < w; x++ {
			p := img.RGBA64At(bounds.Min.X+x, bounds.Min.Y+y)
			// Only opaque pixels. Compare promoted unsigned channels without subtracting.
			if p.A != 65535 {
				continue
			}
			r, g, b := p.R>>8, p.G>>8, p.B>>8
			index := (y/edge)*cols + x/edge
			if g >= 140 && g >= max(r, b)+50 {
				if keep != nil {
					keep(image.Pt(x, y).Add(bounds.Min))
				}
				out.Green++
				tiles[index].green++
			} else if min(r, b) >= 125 && min(r, b) >= g+40 {
				tiles[index].magenta++
			}
		}
	}
	for i, t := range tiles {
		if n := min(t.green, t.magenta); n > out.Paired {
			out.Paired = n
			out.Tile = image.Pt(i%cols*edge, i/cols*edge)
		}
	}
	return out
}
