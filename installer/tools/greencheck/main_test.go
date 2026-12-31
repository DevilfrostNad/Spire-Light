package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCommands(t *testing.T) {
	for _, scene := range []string{"pan", "fixed", "corridor"} {
		s, err := commands(scene)
		if err != nil || !strings.HasSuffix(s, "; quit") || strings.Contains(s, "save") {
			t.Fatal(scene, s, err)
		}
		if scene == "corridor" {
			if strings.Count(s, "screenshot ") != 8 || !strings.Contains(s, "screenshot trask; dump corridor;") || strings.Count(s, "screenshot plus") != 3 {
				t.Fatal(s)
			}
			continue
		}
		if strings.Contains(s, "path bridge.path") != (scene == "pan") || strings.Count(s, "screenshot fight") != 12 || strings.Count(s, "screenshot "+scene) != 36 || !strings.Contains(s, "dump "+scene+"36;") {
			t.Fatal(s)
		}
	}
	if _, err := commands("invalid"); err == nil {
		t.Fatal("unknown scene")
	}
}

func TestPixelBoundaries(t *testing.T) {
	for _, s := range []struct{ w, h, x, y int }{{1280, 720, 181, 154}, {1920, 1080, 272, 231}} {
		im := image.NewNRGBA(image.Rect(0, 0, s.w, s.h))
		green := color.NRGBA{90, 140, 90, 255}
		im.Set(s.x-1, s.y-1, green) // minimap
		im.Set(s.x, s.y-1, green)
		im.Set(s.x-1, s.y, green)
		im.Set(500, 500, color.NRGBA{0, 255, 0, 254})
		im.Set(501, 500, color.NRGBA{0, 139, 0, 255})
		im.Set(502, 500, color.NRGBA{91, 140, 0, 255})
		im.Set(503, 500, color.NRGBA{0, 140, 91, 255})
		im.Set(504, 500, color.NRGBA{255, 0, 255, 255})
		if n := scan(im).green; n != 2 {
			t.Fatalf("%dx%d: got %d pixels", s.w, s.h, n)
		}
	}
}

const valid = `{"facts":{"sim":{"module":"end_m01aa"},"play":{"soles_m":[29,145,0]},"rtwp":{"me":{"sim_in_combat":true}},"pipelines":{"failed":0}}}`

func put(t *testing.T, dir, base string, b []byte) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, base), b, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestRejectFalsePass(t *testing.T) {
	dir := t.TempDir()
	for _, s := range []string{"{", "{}", strings.Replace(valid, "end_m01aa", "tar_m02af", 1), strings.Replace(valid, "145", "134", 1), strings.Replace(valid, "true", "false", 1), strings.Replace(valid, "failed", "unknown", 1), strings.Replace(valid, "failed\":0", "failed\":1", 1)} {
		put(t, dir, "fight01.json", []byte(s))
		if err := checkDump(dir, "fight01", true); err == nil {
			t.Fatal(s)
		}
	}
	put(t, dir, "fight01.json", []byte(valid))
	if err := checkDump(dir, "fight01", true); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"pan", "fixed", "unused"} {
		if _, err := series(dir, name); err == nil {
			t.Fatal("accepted incomplete series", name)
		}
	}
}

func fixture(t *testing.T, size int) []byte {
	t.Helper()
	im := image.NewRGBA(image.Rect(0, 0, size, size))
	im.Set(size-1, size-1, color.RGBA{0, 255, 0, 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, im); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestCaptureNamesMatchReader(t *testing.T) {
	frame := fixture(t, 8)
	for _, scene := range []string{"pan", "fixed", "corridor"} {
		dir := t.TempDir()
		script, err := commands(scene)
		if err != nil {
			t.Fatal(err)
		}
		for _, cmd := range strings.Split(script, "; ") {
			if name, ok := strings.CutPrefix(cmd, "screenshot "); ok {
				put(t, dir, name+".png", frame)
			}
			if name, ok := strings.CutPrefix(cmd, "dump "); ok {
				put(t, dir, name+".json", []byte(valid))
			}
		}
		rows, err := series(dir, scene)
		if err != nil {
			t.Fatal(scene, err)
		}
		want := 48
		if scene == "corridor" {
			want = 4
		}
		if len(rows) != want {
			t.Fatalf("%s: got %d frames", scene, len(rows))
		}
	}
}

func TestMixedSpecks(t *testing.T) {
	img := image.NewNRGBA(image.Rect(11, 7, 141, 104))
	for y := 0; y < 8; y++ {
		// Coordinates for the result start at the upper left of the frame,
		// even when a test uses a subimage with a non-zero origin.
		img.Set(11+32, 7+64+y, color.NRGBA{90, 140, 90, 255})
		img.Set(11+64, 7+64+y, color.NRGBA{125, 85, 125, 255})
		img.Set(11+33, 7+64+y, color.NRGBA{125, 86, 125, 255})
		img.Set(11+34, 7+64+y, color.NRGBA{125, 85, 125, 254})
		img.Set(11+35, 7+64+y, color.NRGBA{124, 20, 255, 255})
		img.Set(11+1, 7+y, color.NRGBA{0, 255, 0, 255})
		img.Set(11+2, 7+y, color.NRGBA{255, 0, 255, 255})
	}
	r := scan(img)
	if r.green != 8 || r.paired != 0 || r.review(250, 1) || !r.review(8, 0) {
		t.Fatal("incorrect threshold or tile separation", r)
	}
	for y := 0; y < 8; y++ {
		img.Set(11+63, 7+64+y, color.NRGBA{125, 85, 125, 255})
	}
	r = scan(img)
	if r.green != 8 || r.paired != 8 || !r.review(250, 8) || r.review(250, 9) || r.review(250, 0) || r.tile != image.Pt(32, 64) {
		t.Fatal("missed mixed tile or incorrect override", r)
	}
	var out bytes.Buffer
	flag, err := report(&out, []result{r}, 250, 8)
	if err != nil || !flag || !strings.Contains(out.String(), ",8,true,8,32,64") {
		t.Fatal(out.String(), flag, err)
	}
}

func TestCorridor(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "corridor.json", []byte(valid))
	for _, name := range []string{"trask", "plus6", "plus18", "plus42"} {
		put(t, dir, name+".png", fixture(t, 8))
	}
	rows, err := series(dir, "corridor")
	if err != nil || len(rows) != 4 {
		t.Fatal(rows, err)
	}
	for _, threshold := range []int{1, 2} {
		var out bytes.Buffer
		flagged, err := report(&out, rows, threshold, 8)
		if err != nil || flagged != (threshold == 1) || strings.Count(out.String(), ",8,8,1,") != 4 {
			t.Fatal(out.String(), flagged, err)
		}
	}
	for _, bad := range [][]byte{fixture(t, 9), []byte("not a PNG")} {
		put(t, dir, "plus6.png", bad)
		if _, err := series(dir, "corridor"); err == nil {
			t.Fatal("bad frame accepted")
		}
	}
}
