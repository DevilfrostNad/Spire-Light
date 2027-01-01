package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
)

func TestSweepPairIntegrity(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	script, err := sweepScript(320)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := json.Marshal(map[string]any{"headless": true, "script": script})
	if err != nil {
		t.Fatal(err)
	}
	state := func(index int, digit string) []byte {
		return []byte(fmt.Sprintf(`{"frame":%d,"facts":{"sim":{"module":"end_m01aa","tick":%d,"hash":"%s","source":"replay"},"play":{"soles_m":[30,144,0]},"rtwp":{"me":{"sim_in_combat":true}},"duel":{"rules":"ja"},"pipelines":{"total":33,"failed":0,"waiting":0},"level_particles":[{"samples":1,"effects":"high","quads":5,"half_res_particles":0,"view_pixels":2073600}]}}`, index+10, 320+index*8, strings.Repeat(digit, 64)))
	}
	for _, dir := range []string{a, b} {
		put(t, dir, "manifest.json", doc)
		for i := range sweepFrames {
			name := fmt.Sprintf("sweep%02d", i+1)
			put(t, dir, name+".json", state(i, "a"))
			// These are never decoded. Even the last tick must pass first.
			put(t, dir, name+".png", []byte("placeholder"))
		}
	}
	reject := func(other string, tick int, reason string) {
		t.Helper()
		var out bytes.Buffer
		if _, err := compareSweeps(&out, a, other, tick, 1, 8); err == nil || !strings.Contains(err.Error(), reason) || out.Len() != 0 {
			t.Fatal(reason, err, out.String())
		}
	}
	reject(a, 320, "repeated PNG")
	reject(b, 321, "unexpected particle sequence")
	put(t, b, "sweep48.json", state(47, "b"))
	reject(b, 320, "states differ at tick 696")
}

func TestSweepPairReview(t *testing.T) {
	dirs := [2]string{t.TempDir(), t.TempDir()}
	img := image.NewRGBA(image.Rect(0, 0, 1920, 1080))
	save := func(dir, name string) {
		t.Helper()
		var body bytes.Buffer
		if err := png.Encode(&body, img); err != nil {
			t.Fatal(err)
		}
		put(t, dir, name+".png", body.Bytes())
	}
	save(dirs[0], "sweep13")
	img.Set(800, 500, color.RGBA{0, 255, 0, 255})
	img.Set(801, 500, color.RGBA{255, 0, 255, 255})
	save(dirs[1], "sweep13")
	one := sweepPair{name: "sweep13", tick: 416, hash: "test", elapsed: [2]int{1, 1}, quads: [2]int{0, 2}}
	var out bytes.Buffer
	flagged, err := pairedRows(&out, dirs, []sweepPair{one}, 5, 1)
	if err != nil || !flagged || !strings.Contains(out.String(), "sweep13,416,test,0,2,0,1,0,1,false,true") {
		t.Fatal(err, out.String())
	}
	out.Reset()
	flagged, err = pairedRows(&out, dirs, []sweepPair{one}, 5, 0)
	if err != nil || flagged {
		t.Fatal(err, out.String())
	}
	out.Reset()
	if _, err = pairedRows(&out, dirs, []sweepPair{one, {name: "sweep14"}}, 5, 0); err == nil || out.Len() != 0 {
		t.Fatal("partial output", err)
	}
	save(dirs[0], "sweep14")
	save(dirs[1], "sweep14")
	repeated := sweepPair{name: "sweep14", tick: 424, hash: "new", elapsed: [2]int{2, 2}}
	if _, err = pairedRows(&out, dirs, []sweepPair{one, repeated}, 5, 0); err == nil || !strings.Contains(err.Error(), "repeated image") || out.Len() != 0 {
		t.Fatal("duplicate pixels under a different file name", err)
	}
}
