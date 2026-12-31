package main

import (
	"encoding/csv"
	"fmt"
	"image"
	"image/color"
	"io"
	"os"
	"path/filepath"
	"strconv"
)

// Align the surrounding texture without using the colour of the point
// under investigation. A close match alone does not identify a material.
const radius, search, maxPoints = 9, 8, 64
const channels = ((2*radius+1)*(2*radius+1) - 1) * 3

func difference(a, b uint16) int {
	return max(int(a>>8), int(b>>8)) - min(int(a>>8), int(b>>8))
}

func patchError(left, right image.RGBA64Image, p, shift image.Point) int {
	sum := 0
	for y := p.Y - radius; y <= p.Y+radius; y++ {
		for x := p.X - radius; x <= p.X+radius; x++ {
			if x == p.X && y == p.Y {
				continue
			}
			a, b := left.RGBA64At(x, y), right.RGBA64At(x+shift.X, y+shift.Y)
			sum += difference(a.R, b.R) + difference(a.G, b.G) + difference(a.B, b.B)
		}
	}
	return sum
}

type textureMatch struct {
	shift         image.Point
	before, after int
	centre        color.RGBA64
}

func align(left, right image.RGBA64Image, p image.Point) (textureMatch, bool) {
	if left.Bounds() != right.Bounds() || !p.In(left.Bounds().Inset(radius+search)) {
		return textureMatch{}, false
	}
	best := textureMatch{after: channels*255 + 1}
	distance := 0
	for x := -search; x <= search; x++ {
		for y := -search; y <= search; y++ {
			d := image.Pt(x, y)
			cost := patchError(left, right, p, d)
			if x == 0 && y == 0 {
				best.before = cost
			}
			if cost < best.after || cost == best.after && x*x+y*y < distance {
				best.after, best.shift, distance = cost, d, x*x+y*y
			}
		}
	}
	best.centre = right.RGBA64At(p.X+best.shift.X, p.Y+best.shift.Y)
	return best, true
}

func comparePoints(name string, a, b image.RGBA64Image, threshold, cluster int) ([][]string, bool, error) {
	if a.Bounds() != b.Bounds() {
		return nil, false, fmt.Errorf("%s: capture size changed", name)
	}
	var points []image.Point
	left := scanPoints(a, func(p image.Point) {
		if len(points) < maxPoints {
			points = append(points, p)
		}
	})
	right := scan(b)
	flagged := left.review(threshold, cluster) || right.review(threshold, cluster)
	base := []string{name, strconv.Itoa(left.green), strconv.Itoa(right.green), strconv.FormatBool(flagged)}
	if left.green > maxPoints {
		return nil, false, fmt.Errorf("%s: more than %d green pixels, inspect dense areas without -compare", name, maxPoints)
	}
	if len(points) == 0 {
		return [][]string{append(base, "none", "", "", "", "", "", "", "", "")}, flagged, nil
	}
	var rows [][]string
	for _, p := range points {
		x, y := strconv.Itoa(p.X), strconv.Itoa(p.Y)
		m, ok := align(a, b, p)
		if !ok {
			rows = append(rows, append(base, "border", x, y, "", "", "", "", "", ""))
			continue
		}
		errText := func(n int) string { return fmt.Sprintf("%.2f", float64(n)/channels) }
		v := m.centre
		green := int(v.G>>8) - max(int(v.R>>8), int(v.B>>8))
		rows = append(rows, append(base, "sample", x, y, strconv.Itoa(m.shift.X), strconv.Itoa(m.shift.Y),
			errText(m.before), errText(m.after), strconv.Itoa(int(v.G>>8)), strconv.Itoa(green)))
	}
	return rows, flagged, nil
}

func compareReport(out io.Writer, dir, other string, tick, threshold, cluster int) (bool, error) {
	var state string
	for _, root := range []string{dir, other} {
		if _, err := measure(root, "replay", tick); err != nil {
			return false, err
		}
		var d timingDump
		if err := readTiming(root, "last2", &d); err != nil {
			return false, err
		}
		if state != "" && state != d.Facts.Sim.Hash {
			return false, fmt.Errorf("replay states differ at tick %d", tick)
		}
		state = d.Facts.Sim.Hash
	}
	rows := [][]string{{"camera", "green", "other_green", "review", "status", "x", "y", "dx", "dy", "mae", "aligned_mae", "other_g", "other_green_margin"}}
	flagged := false
	for _, name := range []string{"fight", "glass"} {
		var imgs [2]image.RGBA64Image
		var first os.FileInfo
		for i, root := range []string{dir, other} {
			info, err := os.Stat(filepath.Join(root, name+".png"))
			if err != nil {
				return false, err
			}
			if i == 0 {
				first = info
			} else if os.SameFile(first, info) {
				return false, fmt.Errorf("%s: repeated PNG", name)
			}
			imgs[i], err = loadPNG(root, name)
			if err != nil {
				return false, err
			}
			if imgs[i].Bounds().Size() != image.Pt(1920, 1080) {
				return false, fmt.Errorf("%s: expected a 1080p capture", name)
			}
		}
		group, review, err := comparePoints(name, imgs[0], imgs[1], threshold, cluster)
		if err != nil {
			return false, err
		}
		rows = append(rows, group...)
		flagged = flagged || review
	}
	return flagged, csv.NewWriter(out).WriteAll(rows)
}
