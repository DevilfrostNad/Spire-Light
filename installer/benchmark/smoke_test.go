package benchmark

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"spirelight/internal/green"
)

func validSmoke(i int) snapshot {
	var d snapshot
	zero := 0
	d.Frame = i + 20
	f := &d.Facts
	f.Sim.Module = "end_m01aa"
	f.Sim.Source = "live"
	f.Sim.Tick = int64(375 + i*8)
	f.Sim.Hash = fmt.Sprintf("%064x", i+1)
	d.Elapsed = (i + 1) * 16
	f.Sim.Faults = []json.RawMessage{}
	f.Sim.CapHits = &zero
	f.FSR.State = "starting"
	f.FSR.Failures = &zero
	f.FSR.Fallback = json.RawMessage("null")
	f.Pipelines.Total = 100
	f.UI.Window = []float64{1920, 1080}
	f.Vitals.Views.Mean = 2
	f.FrameGen.Action = "disabled"
	f.FrameGen.Generated = &zero
	f.Particles = []smokeParticles{{Samples: 1, Effects: "high", Half: &zero, Pixels: 2073600, Quads: 140}}
	return d
}

func TestSmokeState(t *testing.T) {
	for _, change := range []func(*snapshot){
		func(d *snapshot) { d.Frame = 19 },
		func(d *snapshot) { d.Facts.Sim.CapHits = nil },
		func(d *snapshot) { x := 1; d.Facts.Sim.CapHits = &x },
		func(d *snapshot) { d.Facts.Sim.Faults = nil },
		func(d *snapshot) { d.Facts.Sim.Faults = []json.RawMessage{json.RawMessage("1")} },
		func(d *snapshot) { d.Facts.FSR.HoldsContext = true },
		func(d *snapshot) { d.Facts.FSR.State = "" },
		func(d *snapshot) { d.Facts.FSR.Failures = nil },
		func(d *snapshot) { d.Facts.FSR.Fallback = json.RawMessage(`"taa"`) },
		func(d *snapshot) { d.Facts.Sim.Module = "other" },
		func(d *snapshot) { d.Facts.Sim.Tick++ },
		func(d *snapshot) { d.Facts.Sim.Source = "replay" },
		func(d *snapshot) { d.Facts.Sim.Hash = strings.Repeat("?", 64) },
		func(d *snapshot) { d.Facts.Pipelines.Waiting = 1 },
		func(d *snapshot) { d.Facts.FrameGen.Action = "enabled" },
		func(d *snapshot) { d.Facts.UI.Window[1] = 720 },
		func(d *snapshot) { d.Facts.Particles = nil },
		func(d *snapshot) { d.Facts.Particles[0].Quads = 0 },
		func(d *snapshot) { d.Facts.Particles[0].Half = nil },
		func(d *snapshot) { d.Facts.Particles[0].Samples = 4 },
		func(d *snapshot) { d.Facts.Particles[0].Effects = "low" },
	} {
		d := validSmoke(0)
		change(&d)
		if smokeState(d, 0, 19, false) {
			t.Fatal("accepted invalid sample")
		}
	}
	d := validSmoke(31)
	if !smokeState(d, 31, 50, false) || smokeState(d, 31, 50, true) {
		t.Fatal("wrong native state")
	}
	f := &d.Facts.FSR
	zero := 0
	f.State = "ready"
	f.HoldsContext = true
	f.Failures = &zero
	f.Fallback = json.RawMessage("null")
	if !smokeState(d, 31, 50, true) || smokeState(d, 31, 50, false) {
		t.Fatal("wrong FSR state")
	}
	f.Fallback = json.RawMessage(`"taa"`)
	if smokeState(d, 31, 50, true) {
		t.Fatal("accepted fallback")
	}
}

func TestSmokeReport(t *testing.T) {
	dir := t.TempDir()
	var b bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 1920, 1080))
	for y := range 10 {
		for x := range 25 {
			img.SetRGBA(x+320, y+320, color.RGBA{G: 220, A: 255})
		}
		img.SetRGBA(346, y+320, color.RGBA{R: 220, B: 220, A: 255})
	}
	encoder := png.Encoder{CompressionLevel: png.BestSpeed}
	for i := range green.Frames {
		img.SetRGBA(800, 500, color.RGBA{R: uint8(i), A: 255})
		b.Reset()
		if err := encoder.Encode(&b, img); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, fmt.Sprintf("p%d", i))
		d, err := json.Marshal(validSmoke(i))
		if err != nil || os.WriteFile(path+".json", d, 0600) != nil || os.WriteFile(path+".png", b.Bytes(), 0600) != nil {
			t.Fatal("fixture")
		}
	}
	prev := 0
	r, err := readSmoke(context.Background(), dir, false, func(n int, _ string) {
		if n <= prev || n >= 100 {
			t.Fatal(n)
		}
		prev = n
	})
	if err != nil || r.Frames != 32 || r.smoke != (smokeSummary{patches: 32, paired: 32, dots: 32, peak: 250}) {
		t.Fatal(r, err)
	}
	r.MergeTransparency = true
	if msg := r.String(); !strings.Contains(msg, "250") || !strings.Contains(msg, "Раздельно") || strings.Contains(msg, "FPS") {
		t.Fatal(msg)
	}
	r.MergeTransparency = false
	r.GuardTransparency = true
	if msg := r.String(); !strings.Contains(msg, "не подтвердил") || strings.Contains(msg, "250") {
		t.Fatal(msg)
	}
	r.GuardObserved = true
	r.smoke = smokeSummary{}
	if msg := r.String(); !strings.Contains(msg, "Пороги в этой сцене не достигнуты") || !strings.Contains(msg, "С защитой") {
		t.Fatal(msg)
	}
	ctx, stop := context.WithCancel(context.Background())
	stop()
	if _, err := readSmoke(ctx, dir, false, nil); err == nil {
		t.Fatal("canceled")
	}
	if err := os.WriteFile(filepath.Join(dir, "p0.png"), b.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if got, err := readSmoke(context.Background(), dir, false, func(int, string) {}); err == nil || !strings.Contains(err.Error(), "Кадр 32") || got.Frames != 0 {
		t.Fatal("duplicate accepted", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "p0.png"), b.Bytes()[:100], 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := readSmoke(context.Background(), dir, false, nil); err == nil {
		t.Fatal("partial image")
	}
}

func TestSmokeSettings(t *testing.T) {
	c := fixture(t, "missing")
	c.Settings = maps.Clone(c.Settings)
	c.Scene = Smoke
	if _, err := c.settings(); err == nil {
		t.Fatal("wrong size")
	}
	for k, v := range map[string]string{"size": defaults, "lighting": "enhanced", "effects": "high", "msaa": "taa"} {
		c.Settings["display."+k] = v
	}
	opts, err := c.settings()
	if err != nil || opts["display.frame_gen"] != "off" {
		t.Fatal(opts, err)
	}
	args := c.Scene.arguments(c.Profile, defaults)
	if args[4] != "end_m01aa" || args[len(args)-1] != green.Script() || args[len(args)-3] != "1920x1080" {
		t.Fatal("wrong command")
	}
}
