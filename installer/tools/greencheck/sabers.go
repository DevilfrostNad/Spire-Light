package main

import (
	"encoding/csv"
	"fmt"
	"image"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
)

// The staging area is independent of the player's saves. The camera, in
// metres, looks along +X, tilted down 7 degrees. KJK uses a vertical FOV.
const saberSetup = "wait world; tick 400; arena god; arena spawn g_darkjedi01; arena spawn g_darkjedi03; arena spawn g_sithtroop01; wait 10f; " +
	"camera 88.25 146.35 5.41 0 -7 60; "

const saberScript = saberSetup + "tick 650; wait 4s; dump b1; screenshot b1; " +
	"tick 780; wait 30f; dump b2; screenshot b2; tick 920; wait 30f; dump b3; screenshot b3; " +
	"wait 1s; dump ready; tick run; wait 8s; dump last; screenshot last; quit"

type blade struct{ Hilt, Tip []float64 }

const sparkFrames = 31

func sparkScript() string {
	var b strings.Builder
	b.WriteString(saberSetup + "tick 1820; wait 4s; ")
	for i := 1; i <= sparkFrames; i++ {
		fmt.Fprintf(&b, "tick %d; dump s%d; screenshot s%d; ", 1890+(i-1)*3, i, i)
	}
	return b.String() + "dump last; quit"
}

// One approaching blade leaves the picture in this sequence. Screen the
// entire frame instead of projecting off-camera endpoints onto the image.
func sparkReport(out io.Writer, dir string, threshold, cluster int) (bool, error) {
	if err := saberManifest(dir, sparkScript()); err != nil {
		return false, err
	}
	rows := [][]string{{"frame", "tick", "hash", "samples", "view_pixels", "volumetrics", "active", "green", "review", "paired", "tile_x", "tile_y", "projected", "core", "red", "blue"}}
	var prev timingDump
	flagged := false
	for i := 1; i <= sparkFrames; i++ {
		name := fmt.Sprintf("s%d", i)
		var d timingDump
		if err := readTiming(dir, name, &d); err != nil {
			return false, err
		}
		if err := checkSaber(d, "sparks"); err != nil {
			return false, fmt.Errorf("%s: %w", name, err)
		}
		f := d.Facts
		if f.Sim.Tick != 1890+(i-1)*3 || d.Frame <= prev.Frame || d.Elapsed <= prev.Elapsed || f.Sim.Hash == prev.Facts.Sim.Hash {
			return false, fmt.Errorf("%s: incorrect strike sequence", name)
		}
		p := f.Particles[0]
		if p.Samples <= 0 || p.Pixels <= 0 {
			return false, fmt.Errorf("%s: invalid particle view", name)
		}
		if i > 1 {
			last, light := prev.Facts.Particles[0], prev.Facts.Light
			if p.Samples != last.Samples || p.Pixels != last.Pixels || *f.Light.Active != *light.Active ||
				*f.Light.Enabled != *light.Enabled || f.Light.Quality != light.Quality {
				return false, fmt.Errorf("%s: inconsistent sampling, resolution or volumetric lighting", name)
			}
		}
		pixels, err := loadPNG(dir, name)
		if err != nil {
			return false, err
		}
		r := scan(pixels)
		if r.size != image.Pt(1920, 1080) {
			return false, fmt.Errorf("%s: expected a 1080p capture", name)
		}
		review := r.review(threshold, cluster)
		flagged = flagged || review
		row := []string{name, strconv.Itoa(f.Sim.Tick), f.Sim.Hash, strconv.Itoa(p.Samples), strconv.FormatFloat(p.Pixels, 'f', 0, 64), f.Light.Quality, strconv.FormatBool(*f.Light.Active), strconv.Itoa(r.green), strconv.FormatBool(review)}
		row = append(row, r.location()...)
		rows = append(rows, append(row, strikeSamples(pixels, f.Ends)...))
		prev = d
	}
	return flagged, csv.NewWriter(out).WriteAll(rows)
}

func project(p []float64, size image.Point) (image.Point, error) {
	if len(p) != 3 {
		return image.Point{}, fmt.Errorf("missing blade endpoint")
	}
	x, y, z := p[0]-88.25, p[1]-146.35, p[2]-5.41
	s, c := math.Sincos(-7 * math.Pi / 180)
	depth := x*c + z*s
	if depth <= 0.01 {
		return image.Point{}, fmt.Errorf("endpoint behind camera")
	}
	scale := float64(size.Y) / (2 * math.Tan(math.Pi/6) * depth)
	pt := image.Pt(int(math.Round(float64(size.X)/2-y*scale)), int(math.Round(float64(size.Y)/2-(z*c-x*s)*scale)))
	if !pt.In(image.Rectangle{Max: size}) {
		return image.Point{}, fmt.Errorf("endpoint outside frame")
	}
	return pt, nil
}

// Nine samples along each projected segment. A white core and an adjacent
// coloured glow may overlap other effects. A hidden blade may have neither.
// Keep these counts separate from the green/magenta review flag.
func bladeSamples(img image.RGBA64Image, ends []blade) ([3]string, error) {
	var out [3]string
	bounds := img.Bounds()
	var hits bladeHits
	for _, b := range ends {
		start, err := project(b.Hilt, bounds.Size())
		if err != nil {
			return out, err
		}
		end, err := project(b.Tip, bounds.Size())
		if err != nil {
			return out, err
		}
		if start == end {
			return out, fmt.Errorf("zero projected blade length")
		}
		for i := 1; i <= 9; i++ {
			pt := start.Mul(10 - i).Add(end.Mul(i)).Div(10).Add(bounds.Min)
			hits.sample(img, pt)
		}
	}
	return [3]string{strconv.Itoa(hits.core), strconv.Itoa(hits.red), strconv.Itoa(hits.blue)}, nil
}

type bladeHits struct {
	inside, core, red, blue int
}

func (hits *bladeHits) sample(img image.RGBA64Image, pt image.Point) {
	bounds := img.Bounds()
	radius := bounds.Dy() / 90
	hits.inside++
	white, rimR, rimB := false, false, false
	for y := -radius; y <= radius; y++ {
		for x := -radius; x <= radius; x++ {
			q := pt.Add(image.Pt(x, y))
			if x*x+y*y > radius*radius || !q.In(bounds) {
				continue
			}
			p := img.RGBA64At(q.X, q.Y)
			if p.A != 65535 {
				continue
			}
			r, g, b := p.R>>8, p.G>>8, p.B>>8
			white = white || min(r, g, b) >= 210
			rimR = rimR || r >= 210 && r >= max(g, b)+45
			rimB = rimB || b >= 210 && b >= max(r, g)+35
		}
	}
	if white {
		hits.core++
		if rimR {
			hits.red++
		}
		if rimB {
			hits.blue++
		}
	}
}

// Project evenly spaced world positions, not clamped endpoints. The
// denominator changes when part of the blade passes outside the picture.
func strikeSamples(img image.RGBA64Image, ends []blade) []string {
	var hits bladeHits
	for _, b := range ends {
		for step := 1; step <= 9; step++ {
			var p [3]float64
			for i := range p {
				p[i] = b.Hilt[i] + (b.Tip[i]-b.Hilt[i])*float64(step)/10
			}
			if pt, err := project(p[:], img.Bounds().Size()); err == nil {
				hits.sample(img, pt.Add(img.Bounds().Min))
			}
		}
	}
	return []string{strconv.Itoa(hits.inside), strconv.Itoa(hits.core), strconv.Itoa(hits.red), strconv.Itoa(hits.blue)}
}

func checkSaber(d timingDump, scene string) error {
	f := d.Facts
	w := f.RTWP.Me.Weapon
	if f.Sim.Module != "tat_m17aa" || !stateHash.MatchString(f.Sim.Hash) || f.Duel.Rules != "ja" || !f.RTWP.Me.InCombat || !w.Drawn || !w.Lit || !slices.Equal(w.Shown, []string{"w_lghtsbr_001"}) {
		return fmt.Errorf("expected a JA fight with a lit lightsaber on Tatooine at tick %d", f.Sim.Tick)
	}
	if f.Pipelines.Failed == nil || *f.Pipelines.Failed != 0 || f.Pipelines.Waiting == nil || *f.Pipelines.Waiting != 0 || f.Pipelines.Total < 1 || len(f.Particles) != 1 {
		return fmt.Errorf("check particle view and pipelines")
	}
	for _, b := range f.Ends {
		if len(b.Hilt) != 3 || len(b.Tip) != 3 || slices.Equal(b.Hilt, b.Tip) {
			return fmt.Errorf("invalid blade segment")
		}
	}
	p := f.Particles[0]
	if p.Half == nil || *p.Half != 0 || p.Effects != "high" || p.Quads == nil || *p.Quads <= 0 || len(f.Ends) != 3 || f.Light.Blades != 3 {
		return fmt.Errorf("expected high effects, three light sources from blades and three segments")
	}
	if f.Light.Active == nil || f.Light.Enabled == nil || f.Light.Quality == "" {
		return fmt.Errorf("missing volumetric status")
	}
	switch scene {
	case "sabers":
		if p.Samples != 1 || !*f.Light.Active || !*f.Light.Enabled || f.Light.Quality != "high" {
			return fmt.Errorf("expected a single sample and active high volumetric lighting")
		}
	case "sabers-msaa", "sabers-msaa2":
		want := 4
		if scene == "sabers-msaa2" {
			want = 2
		}
		if p.Samples != want || *f.Light.Active || *f.Light.Enabled || f.Light.Quality != "high" {
			return fmt.Errorf("expected MSAA %dx and inactive high volumetric lighting", want)
		}
	case "sparks":
		// The still sequence compares several render paths.
	default:
		return fmt.Errorf("unexpected saber scenario")
	}
	return nil
}

func saberManifest(dir, want string) error {
	var manifest struct {
		Headless bool
		Script   string
	}
	if err := readTiming(dir, "manifest", &manifest); err != nil {
		return err
	}
	if !manifest.Headless || manifest.Script != want {
		return fmt.Errorf("unexpected saber scenario")
	}
	return nil
}

func saberReport(out io.Writer, dir, scene string, threshold, cluster int) (bool, error) {
	if err := saberManifest(dir, saberScript); err != nil {
		return false, err
	}
	records := [][]string{{"frame", "width", "height", "tick", "hash", "green", "review", "paired", "tile_x", "tile_y", "white", "with_red", "with_blue", "frames", "ms", "fps", "p50_ms", "p95_ms", "transparent_draws", "samples", "volumetrics", "active"}}
	flagged := false
	var size image.Point
	var prev timingDump
	for i, name := range []string{"b1", "b2", "b3", "ready", "last"} {
		var d timingDump
		if err := readTiming(dir, name, &d); err != nil {
			return false, err
		}
		tick := d.Facts.Sim.Tick
		if d.Frame <= prev.Frame || d.Elapsed <= prev.Elapsed {
			return false, fmt.Errorf("%s: inconsistent timing", name)
		}
		if name == "last" {
			if tick < 1910 || tick > 2045 || d.Facts.Sim.Hash == prev.Facts.Sim.Hash {
				return false, fmt.Errorf("fight did not advance by about eight seconds")
			}
		} else if tick != [4]int{650, 780, 920, 920}[i] {
			return false, fmt.Errorf("%s: wrong tick", name)
		}
		if err := checkSaber(d, scene); err != nil {
			return false, fmt.Errorf("%s: %w", name, err)
		}
		if name == "ready" {
			if d.Facts.Particles[0].Pixels != float64(size.X*size.Y) {
				return false, fmt.Errorf("inconsistent particle resolution before motion")
			}
			if d.Facts.Sim.Hash != prev.Facts.Sim.Hash {
				return false, fmt.Errorf("changed state at tick 920")
			}
			prev = d
			continue
		}
		pixels, err := loadPNG(dir, name)
		if err != nil {
			return false, err
		}
		r := scan(pixels)
		if i == 0 {
			size = r.size
		}
		if r.size != size || (size != image.Pt(1280, 720) && size != image.Pt(1920, 1080)) || d.Facts.Particles[0].Pixels != float64(size.X*size.Y) {
			return false, fmt.Errorf("%s: expected matching 720p or 1080p captures", name)
		}
		var hits [3]string
		var timing [6]string
		// The final PNG is taken after the moving sample. Only project
		// endpoints at the three held ticks, where pose and image agree.
		if name == "last" {
			timing, err = sampleInterval(prev, d)
		} else {
			hits, err = bladeSamples(pixels, d.Facts.Ends)
		}
		if err != nil {
			return false, fmt.Errorf("%s: %w", name, err)
		}
		review := r.review(threshold, cluster)
		flagged = flagged || review
		row := []string{name, strconv.Itoa(size.X), strconv.Itoa(size.Y), strconv.Itoa(tick), d.Facts.Sim.Hash, strconv.Itoa(r.green), strconv.FormatBool(review)}
		row = append(row, r.location()...)
		row = append(row, hits[:]...)
		row = append(row, timing[:]...)
		records = append(records, append(row, strconv.Itoa(d.Facts.Particles[0].Samples), d.Facts.Light.Quality, strconv.FormatBool(*d.Facts.Light.Active)))
		prev = d
	}
	return flagged, csv.NewWriter(out).WriteAll(records)
}
