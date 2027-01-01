package main

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"

	"spirelight/internal/green"
)

const sweepFrames = 48

// A deterministic series of stepped views, independent of the render speed.
// The first 12 samples face the fight. The next 36 turn across the bridge.
func sweepScript(first int) (string, error) {
	if first <= 0 || first > 2147483647-(sweepFrames-1)*8 {
		return "", fmt.Errorf("set -tick to the start of a recorded fight")
	}
	var b strings.Builder
	b.WriteString("wait world; ")
	for i := range sweepFrames {
		fmt.Fprintf(&b, "tick %d; ", first+8*i)
		if i == 0 {
			b.WriteString("camera 29.5 142.6 1.65 90 -3 76; wait 6s; ")
		}
		if i >= 12 {
			fmt.Fprintf(&b, "camera 35.05 160.15 1.59 %d 1 78; ", 40+3*(i-12))
			if i == 12 {
				b.WriteString("wait 2s; ")
			}
		}
		fmt.Fprintf(&b, "wait 10f; dump sweep%02d; screenshot sweep%02d; ", i+1, i+1)
	}
	b.WriteString("quit")
	return b.String(), nil
}

func sweepState(dir, name string, tick, previous int, fight bool) (timingDump, error) {
	return particleState(dir, name, tick, previous, "replay", fight)
}

func particleState(dir, name string, tick, previous int, source string, requireParticles bool) (timingDump, error) {
	var d timingDump
	if err := checkDump(dir, name, source == "replay"); err != nil {
		return d, err
	}
	if err := readTiming(dir, name, &d); err != nil {
		return d, err
	}
	f := d.Facts
	if f.Sim.Tick != tick || f.Sim.Source != source || (source == "replay" && f.Sim.ReplayMatched != nil && !*f.Sim.ReplayMatched) ||
		!stateHash.MatchString(f.Sim.Hash) || d.Frame <= previous || f.Duel.Rules != "ja" || f.Pipelines.Total < 1 || f.Pipelines.Waiting == nil || *f.Pipelines.Waiting != 0 {
		return d, fmt.Errorf("%s: check input source, combat rules, tick and pipelines", name)
	}
	if len(f.Particles) != 1 {
		return d, fmt.Errorf("%s: expected one particle view", name)
	}
	// A view through glass can be empty, unlike combat and corridor smoke.
	p := f.Particles[0]
	if p.Samples != 1 || p.Half == nil || *p.Half != 0 || p.Effects != "high" || p.Pixels != 1920*1080 || p.Quads == nil || *p.Quads < 0 || (requireParticles && *p.Quads == 0) {
		return d, fmt.Errorf("%s: expected single-sample full resolution particles at 1080p", name)
	}
	return d, nil
}

func sweepReport(out io.Writer, dir string, first, threshold, cluster int) (bool, error) {
	want, err := sweepScript(first)
	if err != nil {
		return false, err
	}
	return particleReport(out, dir, want, threshold, cluster, sweepFrames, 1920, 1080, func(i, prev int) (string, timingDump, error) {
		name := fmt.Sprintf("sweep%02d", i+1)
		d, err := sweepState(dir, name, first+8*i, prev, i < 12)
		return name, d, err
	})
}

func particleManifest(dir, want string) error {
	var m struct {
		Headless bool
		Script   string
	}
	if err := readTiming(dir, "manifest", &m); err != nil {
		return err
	}
	legacySmoke := want == green.Script() && m.Script == green.LegacyScript()
	if !m.Headless || (m.Script != want && !legacySmoke) {
		return fmt.Errorf("unexpected particle sequence or tick")
	}
	return nil
}

func movingCapture(dir, name, hash string, elapsed int, sequence *green.Sequence, width, height int) (result, error) {
	pixels, err := loadPNG(dir, name)
	if err != nil {
		return result{}, fmt.Errorf("%s: %w", name, err)
	}
	size := pixels.Bounds().Size()
	if size.X != width || size.Y != height {
		return result{}, fmt.Errorf("%s: expected a %dx%d capture", name, width, height)
	}
	if !sequence.Add(hash, elapsed, pixels) {
		return result{}, fmt.Errorf("%s: repeated image, state or non-increasing time", name)
	}
	return scan(pixels), nil
}

func particleReport(out io.Writer, dir, want string, threshold, cluster, count, width, height int, sample func(int, int) (string, timingDump, error)) (bool, error) {
	if err := particleManifest(dir, want); err != nil {
		return false, err
	}
	rows := [][]string{{"frame", "tick", "hash", "quads", "green", "review", "paired", "tile_x", "tile_y"}}
	flagged := false
	prev := 0
	var sequence green.Sequence
	for i := range count {
		name, d, err := sample(i, prev)
		if err != nil {
			return false, err
		}
		prev = d.Frame
		r, err := movingCapture(dir, name, d.Facts.Sim.Hash, d.Elapsed, &sequence, width, height)
		if err != nil {
			return false, err
		}
		review := r.review(threshold, cluster)
		flagged = flagged || review
		rows = append(rows, append([]string{name, strconv.Itoa(d.Facts.Sim.Tick), d.Facts.Sim.Hash, strconv.Itoa(*d.Facts.Particles[0].Quads), strconv.Itoa(r.green), strconv.FormatBool(review)}, r.location()...))
	}
	return flagged, csv.NewWriter(out).WriteAll(rows)
}
