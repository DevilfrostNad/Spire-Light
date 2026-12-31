package main

import (
	"encoding/csv"
	"fmt"
	"image"
	"io"
	"os"
	"path/filepath"
	"strconv"
)

// Compare the same simulation at every camera step. A missing capture or a
// mismatched tick must fail the whole run before any CSV reaches the caller.
func compareSweeps(out io.Writer, dir, other string, first, threshold, cluster int) (bool, error) {
	want, err := sweepScript(first)
	if err != nil {
		return false, err
	}
	dirs := [2]string{dir, other}
	for _, root := range dirs {
		if err := particleManifest(root, want); err != nil {
			return false, err
		}
	}
	var prev [2]int
	var samples [sweepFrames]sweepPair
	var seen []os.FileInfo
	for i := range samples {
		frame := &samples[i]
		frame.name = fmt.Sprintf("sweep%02d", i+1)
		frame.tick = first + i*8
		for side, root := range dirs {
			d, err := sweepState(root, frame.name, frame.tick, prev[side], i < 12)
			if err != nil {
				return false, err
			}
			prev[side] = d.Frame
			if side == 1 && frame.hash != d.Facts.Sim.Hash {
				return false, fmt.Errorf("%s: replay states differ at tick %d", frame.name, frame.tick)
			}
			frame.hash = d.Facts.Sim.Hash
			frame.quads[side] = *d.Facts.Particles[0].Quads
			info, err := os.Stat(filepath.Join(root, frame.name+".png"))
			if err != nil {
				return false, err
			}
			if !info.Mode().IsRegular() {
				return false, fmt.Errorf("%s: expected a regular PNG file", frame.name)
			}
			for _, file := range seen {
				if os.SameFile(info, file) {
					return false, fmt.Errorf("%s: repeated PNG", frame.name)
				}
			}
			seen = append(seen, info)
		}
	}
	return pairedRows(out, dirs, samples[:], threshold, cluster)
}

type sweepPair struct {
	name, hash string
	tick       int
	quads      [2]int
}

func pairedRows(out io.Writer, dirs [2]string, samples []sweepPair, threshold, cluster int) (bool, error) {
	rows := [][]string{{"frame", "tick", "hash", "quads", "other_quads", "green", "other_green", "paired", "other_paired", "review", "other_review"}}
	flagged := false
	for _, frame := range samples {
		var pair [2]result
		for side, root := range dirs {
			r, err := inspect(root, frame.name)
			if err != nil {
				return false, err
			}
			if r.size != image.Pt(1920, 1080) {
				return false, fmt.Errorf("%s: expected a 1080p capture", frame.name)
			}
			pair[side] = r
		}
		a, b := pair[0], pair[1]
		left, right := a.review(threshold, cluster), b.review(threshold, cluster)
		flagged = flagged || left || right
		rows = append(rows, []string{frame.name, strconv.Itoa(frame.tick), frame.hash,
			strconv.Itoa(frame.quads[0]), strconv.Itoa(frame.quads[1]), strconv.Itoa(a.green), strconv.Itoa(b.green),
			strconv.Itoa(a.paired), strconv.Itoa(b.paired), strconv.FormatBool(left), strconv.FormatBool(right)})
	}
	return flagged, csv.NewWriter(out).WriteAll(rows)
}
