package main

import (
	"fmt"
	"image"
	"io"
	"math"
	"path/filepath"
	"slices"
	"strings"
)

// All coordinates refer to the fixed, downward-facing Ahto City camera at
// 1920x1080. The cyan count alone misses pale seams in multisampled views.
func bayStats(img image.Image) (int, float64) {
	scale := func(x int) int { return int(math.RoundToEven(float64(x*img.Bounds().Dx()) / 1920)) }
	pixel := func(x, y int) [3]int {
		r, g, b, _ := img.At(x, y).RGBA()
		return [3]int{int(r / 257), int(g / 257), int(b / 257)}
	}
	cyan := 0
	for y := scale(580); y < scale(930); y++ {
		for x := scale(600); x < scale(1660); x++ {
			p := pixel(x, y)
			if p[2] > 160 && p[2]-p[0] > 110 && p[1] > 90 {
				cyan++
			}
		}
	}
	sample := func(center int) [3]float64 {
		var channels [3][]int
		for y := scale(center - 10); y < scale(center+10); y++ {
			for x := scale(1090); x < scale(1110); x++ {
				for i, v := range pixel(x, y) {
					channels[i] = append(channels[i], v)
				}
			}
		}
		var rgb [3]float64
		for i, c := range channels {
			slices.Sort(c)
			rgb[i] = float64(c[(len(c)-1)/2]+c[len(c)/2]) / 2
		}
		return rgb
	}
	a, b := sample(570), sample(595)
	gap := 0.0
	for i := range a {
		gap = max(gap, math.Abs(a[i]-b[i]))
	}
	return cyan, gap
}

func compareBay(out io.Writer, ref, guard string) error {
	if ref == "" || guard == "" {
		return fmt.Errorf("provide both -ref and -guard folders")
	}
	var csv strings.Builder
	csv.WriteString("width,frame,cyan_before,cyan_after,gap_before,gap_after\n")
	var bounds image.Rectangle
	for _, frame := range []string{"a", "b", "c"} {
		name := frame + ".png"
		a, err := load(filepath.Join(ref, name))
		if err != nil {
			return err
		}
		b, err := load(filepath.Join(guard, name))
		if err != nil {
			return err
		}
		if bounds.Empty() {
			bounds = a.Bounds()
		}
		if bounds != a.Bounds() || bounds != b.Bounds() {
			return fmt.Errorf("resolution changed at %s", name)
		}
		n, p := bayStats(a)
		m, q := bayStats(b)
		fmt.Fprintf(&csv, "%d,%s,%d,%d,%.1f,%.1f\n", bounds.Dx(), frame, n, m, p, q)
	}
	_, err := io.WriteString(out, csv.String())
	return err
}
