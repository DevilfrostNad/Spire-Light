// Command dialogcheck compares a fixed Undercity conversation at two sizes.
// It emits small numeric samples. Images and dialogue text stay local.
package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
)

type result struct {
	Size                 int
	Variant              string
	Tick                 int
	Face, Wall, Entrance float64
	TextPixels           int
	SameBar              bool
}

type capture struct {
	Facts struct {
		Sim struct {
			Module string
			Tick   int
		}
		Dialogue struct {
			Dialog string
			Entry  int
			Said   string
		}
		Pipelines struct{ Total, Waiting, Failed int }
		UI        struct{ Window []float64 }
	}
}

// Coordinates use the 720p frame. Average encoded RGB luma in 8-bit units,
// without assuming these samples describe the brightness of a display.
func average(img image.Image, rect image.Rectangle) float64 {
	scale := func(x int) int { return x * img.Bounds().Dy() / 720 }
	var total float64
	n := 0
	for y := scale(rect.Min.Y); y < scale(rect.Max.Y); y++ {
		for x := scale(rect.Min.X); x < scale(rect.Max.X); x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			total += 0.2126*float64(r>>8) + 0.7152*float64(g>>8) + 0.0722*float64(b>>8)
			n++
		}
	}
	return total / float64(n)
}

func bar(img image.Image) ([32]byte, int) {
	var data []byte
	n := 0
	for y := 570 * img.Bounds().Dy() / 720; y < img.Bounds().Dy(); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			r, g, b, a := img.At(x, y).RGBA()
			data = append(data, byte(r>>8), byte(g>>8), byte(b>>8), byte(a>>8))
			if b>>8 > 120 && g>>8 > 60 && r>>8 < 60 {
				n++
			}
		}
	}
	return sha256.Sum256(data), n
}

func verify(dir, v string) error {
	data, err := os.ReadFile(filepath.Join(dir, "settings.json"))
	if err != nil {
		return err
	}
	cfg := map[string]string{}
	if err = json.Unmarshal(data, &cfg); err != nil {
		return err
	}
	want := map[string]string{"display.dark_room_light": "0.35", "display.bloom": "1.00", "display.tonemap": "agx", "display.exposure_bias": "0.0", "display.lighting": "enhanced", "display.msaa": "taa", "display.pbr": "true"}
	switch v {
	case "base":
		want["display.dark_room_light"] = "0.00"
	case "lamp", "lamprepeat", "guard":
	case "aces":
		want["display.tonemap"] = "aces"
	case "ev":
		want["display.exposure_bias"] = "0.3"
	case "nobloom":
		want["display.bloom"] = "0.00"
	default:
		return fmt.Errorf("unknown variant")
	}
	for k, value := range want {
		if cfg[k] != value {
			return fmt.Errorf("check %s", k)
		}
	}
	return nil
}

func read(dir string, height int) (*capture, image.Image, error) {
	var dump capture
	f, err := os.Open(filepath.Join(dir, "loaded.json"))
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	if err = json.NewDecoder(io.LimitReader(f, 16<<20)).Decode(&dump); err != nil {
		return nil, nil, err
	}
	d := dump.Facts
	width := height * 16 / 9
	if d.Sim.Module != "tar_m04aa" || d.Sim.Tick <= 0 || d.Dialogue.Dialog != "tar04_outman041" || d.Dialogue.Entry != 28 ||
		d.Dialogue.Said == "" || d.Pipelines.Total == 0 || d.Pipelines.Waiting != 0 || d.Pipelines.Failed != 0 ||
		len(d.UI.Window) != 2 || d.UI.Window[0] != float64(width) || d.UI.Window[1] != float64(height) {
		return nil, nil, fmt.Errorf("wrong scene, size or renderer state")
	}
	p, err := os.Open(filepath.Join(dir, "scene.png"))
	if err != nil {
		return nil, nil, err
	}
	defer p.Close()
	cfg, err := png.DecodeConfig(io.LimitReader(p, 32<<20))
	if err != nil || cfg.Width != width || cfg.Height != height {
		return nil, nil, fmt.Errorf("wrong PNG size or header")
	}
	if _, err = p.Seek(0, 0); err != nil {
		return nil, nil, err
	}
	img, err := png.Decode(io.LimitReader(p, 32<<20))
	return &dump, img, err
}

func compare(root string) ([]result, error) {
	var rows []result
	var line string
	for _, h := range []int{720, 1080} {
		var reference [32]byte
		for _, v := range []string{"base", "lamp", "ev", "aces", "nobloom", "lamprepeat", "guard"} {
			id := fmt.Sprintf("stage-tone%s%d-classic-03", v, h)
			dir := filepath.Join(root, id)
			if err := verify(dir, v); err != nil {
				return nil, fmt.Errorf("%s: %w", id, err)
			}
			dump, img, err := read(dir, h)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", id, err)
			}
			if line == "" {
				line = dump.Facts.Dialogue.Said
			}
			hash, n := bar(img)
			if n < 100 || line != dump.Facts.Dialogue.Said {
				return nil, fmt.Errorf("review subtitle at %s", id)
			}
			if v == "base" {
				reference = hash
			}
			rows = append(rows, result{Size: h, Variant: v, Tick: dump.Facts.Sim.Tick,
				Face:       average(img, image.Rect(575, 217, 616, 268)),
				Wall:       average(img, image.Rect(780, 222, 1010, 294)),
				Entrance:   average(img, image.Rect(4, 269, 110, 301)),
				TextPixels: n, SameBar: hash == reference})
		}
	}
	return rows, nil
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: dialogcheck scenes")
		os.Exit(2)
	}
	rows, err := compare(os.Args[1])
	if err == nil {
		err = json.NewEncoder(os.Stdout).Encode(rows)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
