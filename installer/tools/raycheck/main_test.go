package main

import (
	"image"
	"maps"
	"strings"
	"testing"
)

func TestBackgroundAlignment(t *testing.T) {
	for _, shift := range []int{-3, 0, 2, 12} {
		img := image.NewNRGBA(image.Rect(0, 0, 1920, 1080))
		for _, p := range [][3]int{{1590, 367, 525}, {1730, 345, 524}, {1880, 323, 521}} {
			for y := p[1] + shift; y <= p[2]+shift; y++ {
				i := img.PixOffset(p[0], y)
				img.Pix[i], img.Pix[i+1], img.Pix[i+2] = 240, 235, 255
			}
		}
		if alignedLamp(img) != (abs(shift) <= 2) {
			t.Fatal(shift)
		}
	}
}

func TestRepeatNoise(t *testing.T) {
	images := [4]*image.NRGBA{}
	for i, row := range [4][5]byte{
		{1, 25, 5, 50, 45}, {2, 25, 15, 50, 43},
		{9, 50, 15, 43, 9}, {12, 0, 25, 43, 11},
	} {
		images[i] = image.NewNRGBA(image.Rect(0, 0, len(row), 1))
		for x, c := range row {
			images[i].Pix[x*4] = c
			images[i].Pix[x*4+1] = c
		}
	}
	d := compare(images[0], images[1], images[2], images[3], images[0].Bounds())
	if d.Consistent != 2 || d.Pixels != 5 || d.LumaDelta >= 0 || d.RepeatAbs <= 0 || d.MeanAbs <= d.RepeatAbs {
		t.Fatal(d)
	}
}

func TestTraceAndCamera(t *testing.T) {
	var c capture
	c.Frame = 8
	f := &c.Facts
	f.Sim.Module = "tat_m17aa"
	f.Sim.Tick = 650
	f.Duel.Rules = "ja"
	f.Sim.Hash = strings.Repeat("a", 64)
	f.Rays.Available, f.Rays.Traced, f.Rays.Held, f.Rays.Frames, f.Rays.Instances = true, true, new(bool), 42, 11
	f.Ledger.Bytes = 1
	f.Camera = []byte(`{"a":1}`)
	f.Pipelines.Failed, f.Pipelines.Waiting, f.Pipelines.Total = new(int), new(int), 110
	shore := reference{Shore: "unk_m41aa"}
	sample := c
	sample.Facts.Sim.Module = "unk_m41aa"
	sample.Facts.Sim.Tick = 375
	sample.Facts.Rtwp.Mode = "kjk.kotor.classic_rtwp"
	w := &sample.Facts.Water
	w.Enabled, w.Modern, w.SSR, w.Active = true, true, "full", true
	w.SDF, w.Frozen = new(bool), new(bool)
	if err := shore.verify(sample, false, 1); err != nil {
		t.Fatal(err)
	}
	*w.Frozen = true
	if shore.verify(sample, false, 1) == nil {
		t.Fatal("mixed live and frozen water")
	}
	var ref reference
	if err := ref.verify(c, false, 1); err != nil {
		t.Fatal(err)
	}
	if ref.verify(c, true, 1) == nil || ref.verify(c, false, 8) == nil {
		t.Fatal("wrong scene or repeated frame")
	}
	for _, edit := range []func(*capture){
		func(c *capture) { c.Facts.Rays.Traced = false },
		func(c *capture) { c.Facts.Rays.Held = nil },
		func(c *capture) { c.Facts.Rays.Instances = 0 },
		func(c *capture) { c.Facts.Pipelines.Waiting = nil },
		func(c *capture) { c.Facts.Camera = []byte(`{"a":2}`) },
		func(c *capture) { c.Facts.Sim.Hash = strings.Repeat("f", 64) },
	} {
		bad := c
		edit(&bad)
		if ref.verify(bad, false, 1) == nil {
			t.Fatal("accepted inconsistent state")
		}
	}
}
func TestOnlyOneEffect(t *testing.T) {
	var ref reference
	v := map[string]string{
		"display.msaa": "taa", "display.shadows": "ultra", "display.ssr": "full", "display.effects": "high",
		"display.lighting": "enhanced", "display.frame_gen": "off", "display.size": "1920x1080",
		"display.rt_direct": "off", "display.rt_gi_strength": "1.00", "display.rt_gi": "false", "display.rt_reflections": "false", "display.gamma": "0.50",
	}
	if err := ref.settings(v, "base"); err != nil {
		t.Fatal(err)
	}
	gi := maps.Clone(v)
	gi["display.rt_gi"] = "true"
	if err := ref.settings(gi, "gi"); err != nil {
		t.Fatal(err)
	}
	if ref.settings(gi, "refl") == nil {
		t.Fatal("wrong variant")
	}
	for k, w := range map[string]string{"display.rt_reflections": "true", "display.rt_direct": "auto", "display.gamma": "0.40"} {
		changed := maps.Clone(gi)
		changed[k] = w
		if ref.settings(changed, "gi") == nil {
			t.Fatal(k)
		}
	}
}
