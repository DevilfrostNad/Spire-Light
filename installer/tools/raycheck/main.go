// Command raycheck compares K1 dialogue, duel and shoreline frames. No game
// assets or dialogue text are included in the output.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"io"
	"maps"
	"os"
	"path/filepath"
	"strings"
)

type capture struct {
	Frame int
	Facts struct {
		Sim struct {
			Module, Hash string
			Tick         int
		}
		Dialogue struct {
			Dialog string
			Entry  int
			Voiced bool
		}
		Rtwp  struct{ Mode string }
		Duel  struct{ Rules string }
		Water struct {
			Enabled     bool
			Frozen, SDF *bool
			Modern      bool `json:"modern_water"`
			SSR         string
			Active      bool `json:"ssr_active"`
		} `json:"spire_water"`
		Camera json.RawMessage `json:"camera_frame"`
		Rays   struct {
			Available, Traced bool
			Held              *bool
			Frames, Instances int
		} `json:"ray_structures"`
		Pipelines struct {
			Total           int
			Failed, Waiting *int
		}
		Ledger struct {
			Bytes uint64 `json:"total_tracked_vram_bytes"`
		} `json:"vram_ledger"`
	}
}

type reference struct {
	Hash, Camera      string
	Options           map[string]string
	WaterState, Shore string
}

func (ref *reference) verify(c capture, talk bool, previous int) error {
	f := c.Facts
	r, p := f.Rays, f.Pipelines
	if c.Frame <= previous || !r.Available || !r.Traced || r.Held == nil || *r.Held ||
		r.Frames <= 0 || r.Instances <= 0 || p.Total <= 0 || p.Failed == nil || p.Waiting == nil || *p.Failed != 0 || *p.Waiting != 0 {
		return fmt.Errorf("incomplete frame, ray structures or pipelines")
	}
	if talk {
		if f.Sim.Module != "end_m01aa" || f.Sim.Tick != 4550 || f.Dialogue.Dialog != "end_trask01" ||
			f.Dialogue.Entry != 57 || !f.Dialogue.Voiced || f.Rtwp.Mode != "kjk.kotor.classic_rtwp" {
			return fmt.Errorf("expected Trask speaking in Classic")
		}
	} else if ref.Shore != "" {
		w := f.Water
		if f.Sim.Module != ref.Shore || f.Sim.Tick != 375 || f.Rtwp.Mode != "kjk.kotor.classic_rtwp" ||
			!w.Enabled || !w.Active || !w.Modern || w.SSR != "full" || w.SDF == nil || w.Frozen == nil {
			return fmt.Errorf("expected Classic shore at tick 375 with enhanced water and full SSR")
		}
		state := fmt.Sprintf("frozen=%t sdf=%t", *w.Frozen, *w.SDF)
		if ref.WaterState == "" {
			ref.WaterState = state
		}
		if ref.WaterState != state {
			return fmt.Errorf("changed water state")
		}
	} else if f.Sim.Module != "tat_m17aa" || f.Sim.Tick != 650 || f.Duel.Rules != "ja" {
		return fmt.Errorf("expected JA arena at tick 650")
	}
	if len(f.Sim.Hash) != 64 || len(f.Camera) < 3 || f.Camera[0] != '{' || f.Ledger.Bytes == 0 {
		return fmt.Errorf("missing state, camera or memory ledger")
	}
	if ref.Hash == "" {
		ref.Hash, ref.Camera = f.Sim.Hash, string(f.Camera)
	}
	if ref.Hash != f.Sim.Hash || ref.Camera != string(f.Camera) {
		return fmt.Errorf("camera or simulation mismatch")
	}
	return nil
}

func (ref *reference) settings(v map[string]string, mode string) error {
	want := map[string]string{
		"display.msaa": "taa", "display.shadows": "ultra", "display.ssr": "full", "display.effects": "high",
		"display.lighting": "enhanced", "display.frame_gen": "off", "display.size": "1920x1080",
		"display.rt_direct": "off", "display.rt_gi_strength": "1.00", "display.rt_gi": "false", "display.rt_reflections": "false",
	}
	switch mode {
	case "base":
	case "gi":
		want["display.rt_gi"] = "true"
	case "refl":
		want["display.rt_reflections"] = "true"
	default:
		return fmt.Errorf("unknown variant")
	}
	for k, w := range want {
		if v[k] != w {
			return fmt.Errorf("unexpected %s", k)
		}
	}
	shared := map[string]string{}
	for k, value := range v {
		if strings.HasPrefix(k, "display.") && k != "display.rt_gi" && k != "display.rt_reflections" {
			shared[k] = value
		}
	}
	if ref.Options == nil {
		ref.Options = shared
	}
	if !maps.Equal(ref.Options, shared) {
		return fmt.Errorf("other graphics options changed")
	}
	return nil
}

func read(dir, name string, limit int64) ([]byte, error) {
	f, err := os.Open(filepath.Join(dir, name))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if st, err := f.Stat(); err != nil || !st.Mode().IsRegular() || st.Size() > limit {
		return nil, fmt.Errorf("unexpected file %s", name)
	}
	return io.ReadAll(io.LimitReader(f, limit))
}

func load(dir, point string, ref *reference, talk bool, prev int) (*image.NRGBA, capture, error) {
	var c capture
	b, err := read(dir, point+".json", 64<<20)
	if err != nil {
		return nil, c, err
	}
	if err = json.Unmarshal(b, &c); err != nil {
		return nil, c, err
	}
	if err = ref.verify(c, talk, prev); err != nil {
		return nil, c, err
	}
	b, err = read(dir, point+".png", 16<<20)
	if err != nil {
		return nil, c, err
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Width != 1920 || cfg.Height != 1080 {
		return nil, c, fmt.Errorf("expected a 1080p PNG")
	}
	src, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, c, err
	}
	dst := image.NewNRGBA(src.Bounds())
	draw.Draw(dst, src.Bounds(), src, image.Point{}, draw.Src)
	if talk && !alignedLamp(dst) {
		return nil, c, fmt.Errorf("Trask background shifted, repeat this capture")
	}
	return dst, c, nil
}

// The reported camera can match even when the final dialogue framing
// differs. Check both edges of the backlight at three fixed columns.
func alignedLamp(img *image.NRGBA) bool {
	for _, mark := range [][3]int{{1590, 367, 525}, {1730, 345, 524}, {1880, 323, 521}} {
		top, bottom := 600, 0
		for y := 290; y < 570; y++ {
			v := img.NRGBAAt(mark[0], y)
			if min(v.R, v.G, v.B) > 190 {
				top = min(top, y)
				bottom = y
			}
		}
		if abs(top-mark[1]) > 2 || abs(bottom-mark[2]) > 2 {
			return false
		}
	}
	return true
}

type difference struct {
	Pixels, Consistent            int
	MeanAbs, RepeatAbs, LumaDelta float64
}

func abs(i int) int {
	if i < 0 {
		return -i
	}
	return i
}

// Input order is base 1, base 2, variant 1, variant 2. A pixel counts
// once if some channel moves by >= 8 in the same direction twice and
// both changes exceed the variation within either pair of repeats.
func compare(a, b, c, d *image.NRGBA, r image.Rectangle) difference {
	var sum, repeat int64
	result := difference{Pixels: r.Dx() * r.Dy()}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			offset := a.PixOffset(x, y)
			consistent := false
			for ch, weight := range [3]float64{0.2126, 0.7152, 0.0722} {
				i := offset + ch
				p, q, u, v := int(a.Pix[i]), int(b.Pix[i]), int(c.Pix[i]), int(d.Pix[i])
				first, second := u-p, v-q
				noise1, noise2 := abs(q-p), abs(v-u)
				sum += int64(abs(first) + abs(second))
				repeat += int64(noise1 + noise2)
				result.LumaDelta += weight * float64(first+second)
				if first*second > 0 && min(abs(first), abs(second)) > max(7, noise1, noise2) {
					consistent = true
				}
			}
			if consistent {
				result.Consistent++
			}
		}
	}
	result.MeanAbs = float64(sum) / float64(result.Pixels*6)
	result.RepeatAbs = float64(repeat) / float64(result.Pixels*6)
	result.LumaDelta /= float64(result.Pixels * 2)
	return result
}

type measurement struct {
	Point, Mode  string
	WaterState   string `json:",omitempty"`
	TrackedBytes [4]uint64
	Areas        map[string]difference
}

func run(prefix, scene string) ([]measurement, error) {
	talk := scene == "talk"
	areas := map[string]image.Rectangle{"view": image.Rect(0, 0, 1920, 1080), "centre": image.Rect(480, 270, 1440, 810)}
	if talk {
		areas = map[string]image.Rectangle{"view": image.Rect(0, 225, 1920, 850), "face": image.Rect(670, 270, 850, 460),
			"wall": image.Rect(1000, 310, 1260, 480), "subtitles": image.Rect(0, 850, 1920, 1080)}
	} else if scene == "bay" || scene == "isle" {
		areas["lower"] = image.Rect(0, 540, 1920, 1080)
	} else if scene != "fight" {
		return nil, fmt.Errorf("unknown scene")
	}
	ref := reference{Shore: map[string]string{"bay": "manm26aa", "isle": "unk_m41aa"}[scene]}
	var rows []measurement
	last := map[string]int{}
	for _, point := range []string{"a", "b", "c"} {
		var imgs [6]*image.NRGBA
		var ledgers [6]uint64
		for i, mode := range []string{"base", "base", "gi", "gi", "refl", "refl"} {
			dir := fmt.Sprintf("%s-%s-%d-%s", prefix, scene, i%2+1, mode)
			if point == "a" {
				raw, err := read(dir, "settings.json", 2<<20)
				if err != nil {
					return nil, err
				}
				var opts map[string]string
				if err = json.Unmarshal(raw, &opts); err != nil {
					return nil, err
				}
				if err = ref.settings(opts, mode); err != nil {
					return nil, err
				}
			}
			img, c, err := load(dir, point, &ref, talk, last[dir])
			if err != nil {
				return nil, fmt.Errorf("%s-%d %s: %w", mode, i%2+1, point, err)
			}
			last[dir] = c.Frame
			imgs[i] = img
			ledgers[i] = c.Facts.Ledger.Bytes
		}
		for n, m := range []string{"gi", "refl"} {
			i := 2 + 2*n
			row := measurement{Point: point, WaterState: ref.WaterState, Mode: m, Areas: map[string]difference{}, TrackedBytes: [4]uint64{ledgers[0], ledgers[1], ledgers[i], ledgers[i+1]}}
			for name, r := range areas {
				row.Areas[name] = compare(imgs[0], imgs[1], imgs[i], imgs[i+1], r)
			}
			rows = append(rows, row)
		}
	}
	return rows, nil
}

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: raycheck PATH_PREFIX talk|fight|bay|isle")
		os.Exit(2)
	}
	rows, err := run(os.Args[1], os.Args[2])
	if err == nil {
		err = json.NewEncoder(os.Stdout).Encode(rows)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
