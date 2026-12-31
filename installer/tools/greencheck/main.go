// Command greencheck screens local KJK captures for bright green
// pixels. A high count calls for visual inspection, not a bug verdict.
package main

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type result struct {
	name   string
	size   image.Point
	green  int
	paired int
	tile   image.Point
}

func (r result) review(threshold, cluster int) bool {
	return r.green >= threshold || (cluster > 0 && r.paired >= cluster)
}

func (r result) location() []string {
	if r.paired == 0 {
		return []string{"0", "", ""}
	}
	return []string{strconv.Itoa(r.paired), strconv.Itoa(r.tile.X), strconv.Itoa(r.tile.Y)}
}

// A damaged patch of glass may have only a handful of green pixels
// beside flecks of magenta. Count both within one small area, excluding
// the same minimap rectangle as the original frame-wide test.
func scan(img image.RGBA64Image) result {
	return scanPoints(img, nil)
}

func scanPoints(img image.RGBA64Image, keep func(image.Point)) result {
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	// Exclude the minimap corner. Round each scaled edge up.
	left, top := (181*w+1279)/1280, (154*h+719)/720
	out := result{size: bounds.Size()}
	const edge = 32
	cols := (w + edge - 1) / edge
	type tile struct{ green, magenta int }
	tiles := make([]tile, cols*((h+edge-1)/edge))
	for y := 0; y < h; y++ {
		from := 0
		if y < top {
			from = left
		}
		for x := from; x < w; x++ {
			p := img.RGBA64At(bounds.Min.X+x, bounds.Min.Y+y)
			// Only opaque pixels. Compare promoted unsigned channels without subtracting.
			if p.A != 65535 {
				continue
			}
			r, g, b := p.R>>8, p.G>>8, p.B>>8
			index := (y/edge)*cols + x/edge
			if g >= 140 && g >= max(r, b)+50 {
				if keep != nil {
					keep(image.Pt(x, y).Add(bounds.Min))
				}
				out.green++
				tiles[index].green++
			} else if min(r, b) >= 125 && min(r, b) >= g+40 {
				tiles[index].magenta++
			}
		}
	}
	for i, t := range tiles {
		if n := min(t.green, t.magenta); n > out.paired {
			out.paired = n
			out.tile = image.Pt(i%cols*edge, i/cols*edge)
		}
	}
	return out
}

func loadPNG(dir, name string) (image.RGBA64Image, error) {
	var out image.RGBA64Image
	f, err := os.Open(filepath.Join(dir, name+".png"))
	if err != nil {
		return out, err
	}
	defer f.Close()
	cfg, err := png.DecodeConfig(f)
	if err != nil {
		return out, err
	}
	if cfg.Width > 7680 || cfg.Height > 4320 {
		return out, fmt.Errorf("image too large: %dx%d", cfg.Width, cfg.Height)
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		return out, err
	}
	img, err := png.Decode(f)
	if err != nil {
		return out, err
	}
	pixels, ok := img.(image.RGBA64Image)
	if !ok {
		return out, fmt.Errorf("unsupported PNG type %T", img)
	}
	return pixels, nil
}

func inspect(dir, name string) (result, error) {
	pixels, err := loadPNG(dir, name)
	if err != nil {
		return result{}, err
	}
	out := scan(pixels)
	out.name = name
	return out, nil
}

// Check the actual fight instead of accepting a static tour or a failed
// attempt to enter the bridge. Only read the facts required for this check.
func checkDump(dir, name string, combat bool) error {
	var d struct {
		Facts struct {
			Sim  struct{ Module string }
			Play struct {
				Soles []float64 `json:"soles_m"`
			}
			RTWP struct {
				Me struct {
					Fighting bool `json:"sim_in_combat"`
				}
			}
			Pipelines struct{ Failed *int }
		}
	}
	f, err := os.Open(filepath.Join(dir, name+".json"))
	if err != nil {
		return err
	}
	defer f.Close()
	if err = json.NewDecoder(io.LimitReader(f, 16<<20)).Decode(&d); err != nil {
		return err
	}
	facts := d.Facts
	if facts.Sim.Module != "end_m01aa" || facts.Pipelines.Failed == nil || *facts.Pipelines.Failed != 0 {
		return fmt.Errorf("%s: require end_m01aa with zero failed pipelines", name)
	}
	if combat {
		pos := facts.Play.Soles
		if !facts.RTWP.Me.Fighting || len(pos) != 3 || pos[0] < 25 || pos[0] > 42 || pos[1] < 136 || pos[1] > 166 {
			return fmt.Errorf("%s: expected combat inside the bridge", name)
		}
	}
	return nil
}

func series(dir, scene string) ([]result, error) {
	var names []string
	switch scene {
	case "corridor":
		if err := checkDump(dir, "corridor", false); err != nil {
			return nil, err
		}
		names = []string{"trask", "plus6", "plus18", "plus42"}
	case "pan", "fixed":
		for _, name := range []string{"fight01", "ready", scene + "36"} {
			if err := checkDump(dir, name, name == "fight01"); err != nil {
				return nil, err
			}
		}
		for i := 1; i <= 12; i++ {
			names = append(names, fmt.Sprintf("fight%02d", i))
		}
		for i := 1; i <= 36; i++ {
			names = append(names, fmt.Sprintf("%s%02d", scene, i))
		}
	default:
		return nil, errors.New("choose corridor, pan or fixed")
	}
	var rows []result
	for _, name := range names {
		r, err := inspect(dir, name)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		if len(rows) > 0 && rows[0].size != r.size {
			return nil, fmt.Errorf("%s: capture size changed", name)
		}
		rows = append(rows, r)
	}
	return rows, nil
}

func report(out io.Writer, rows []result, threshold, cluster int) (bool, error) {
	w := csv.NewWriter(out)
	w.Write([]string{"frame", "width", "height", "green", "review", "paired", "tile_x", "tile_y"})
	flagged := false
	for _, r := range rows {
		review := r.review(threshold, cluster)
		flagged = flagged || review
		w.Write(append([]string{r.name, strconv.Itoa(r.size.X), strconv.Itoa(r.size.Y), strconv.Itoa(r.green), strconv.FormatBool(review)}, r.location()...))
	}
	w.Flush()
	return flagged, w.Error()
}

func main() {
	scene := flag.String("scene", "pan", "pan, fixed, corridor, smoke, sabers, sabers-msaa, sabers-msaa2, sparks, cost, replay or sweep")
	compare := flag.String("compare", "", "match sparse green points against a second replay directory")
	tick := flag.Int("tick", 0, "simulation tick for cost, replay or sweep")
	threshold := flag.Int("threshold", 250, "minimum green pixel count to flag a frame for review")
	cluster := flag.Int("cluster", 8, "minimum count of each colour in a 32x32 tile (0 disables)")
	strict := flag.Bool("strict", false, "exit 1 for frames flagged for review")
	printOnly := flag.Bool("commands", false, "print KJK capture commands without running them")
	flag.Parse()
	*scene = strings.ToLower(*scene)
	timed := *scene == "cost" || *scene == "replay"
	if !timed && *scene != "sweep" && *tick != 0 {
		fmt.Fprintln(os.Stderr, "-tick only applies to cost, replay and sweep")
		os.Exit(2)
	}
	if *compare != "" && (*scene != "replay" || *printOnly) {
		fmt.Fprintln(os.Stderr, "-compare requires -scene replay and a capture directory")
		os.Exit(2)
	}
	if *printOnly && flag.NArg() == 0 {
		var s string
		var err error
		if *scene == "sweep" {
			s, err = sweepScript(*tick)
		} else if timed {
			s, err = timingScript(*scene, *tick)
		} else {
			s, err = commands(*scene)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		fmt.Println(s)
		return
	}
	if *printOnly || flag.NArg() != 1 || *threshold < 1 || *cluster < 0 || *cluster > 512 {
		fmt.Fprintln(os.Stderr, "usage: greencheck [-scene pan|fixed|corridor|smoke|sabers|sabers-msaa|sabers-msaa2|sparks|cost|replay|sweep] [-tick N] [-threshold N] [-cluster N] [-strict] (-commands | CAPTURE_DIR)")
		os.Exit(2)
	}
	var flagged bool
	var err error
	if *compare != "" {
		flagged, err = compareReport(os.Stdout, flag.Arg(0), *compare, *tick, *threshold, *cluster)
	} else if *scene == "sweep" {
		flagged, err = sweepReport(os.Stdout, flag.Arg(0), *tick, *threshold, *cluster)
	} else if *scene == "smoke" {
		flagged, err = smokeReport(os.Stdout, flag.Arg(0), *threshold, *cluster)
	} else if *scene == "sparks" {
		flagged, err = sparkReport(os.Stdout, flag.Arg(0), *threshold, *cluster)
	} else if *scene == "sabers" || *scene == "sabers-msaa" || *scene == "sabers-msaa2" {
		flagged, err = saberReport(os.Stdout, flag.Arg(0), *scene, *threshold, *cluster)
	} else if timed {
		flagged, err = timingReport(os.Stdout, flag.Arg(0), *scene, *tick, *threshold, *cluster)
	} else {
		var rows []result
		rows, err = series(flag.Arg(0), *scene)
		if err == nil {
			flagged, err = report(os.Stdout, rows, *threshold, *cluster)
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if flagged && *strict {
		os.Exit(1)
	}
}
