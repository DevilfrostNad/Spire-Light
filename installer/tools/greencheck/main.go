// Command greencheck screens local Endar Spire captures for bright green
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
	name  string
	size  image.Point
	green int
}

func scan(img image.RGBA64Image) int {
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	// Exclude the minimap corner. Round each scaled edge up.
	left, top := (181*w+1279)/1280, (154*h+719)/720
	count := 0
	for y := 0; y < h; y++ {
		from := 0
		if y < top {
			from = left
		}
		for x := from; x < w; x++ {
			p := img.RGBA64At(bounds.Min.X+x, bounds.Min.Y+y)
			// Only opaque pixels. Compare promoted unsigned channels without subtracting.
			if p.A == 65535 && p.G>>8 >= 140 && p.G>>8 >= max(p.R>>8, p.B>>8)+50 {
				count++
			}
		}
	}
	return count
}

func inspect(dir, name string) (result, error) {
	var out result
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
	return result{name, img.Bounds().Size(), scan(pixels)}, nil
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

func report(out io.Writer, rows []result, threshold int) (bool, error) {
	w := csv.NewWriter(out)
	w.Write([]string{"frame", "width", "height", "green", "review"})
	flagged := false
	for _, r := range rows {
		review := r.green >= threshold
		flagged = flagged || review
		w.Write([]string{r.name, strconv.Itoa(r.size.X), strconv.Itoa(r.size.Y), strconv.Itoa(r.green), strconv.FormatBool(review)})
	}
	w.Flush()
	return flagged, w.Error()
}

func main() {
	scene := flag.String("scene", "pan", "pan, fixed or corridor")
	threshold := flag.Int("threshold", 250, "minimum green pixel count to flag a frame for review")
	strict := flag.Bool("strict", false, "exit 1 for frames flagged for review")
	printOnly := flag.Bool("commands", false, "print KJK capture commands without running them")
	flag.Parse()
	*scene = strings.ToLower(*scene)
	if *printOnly && flag.NArg() == 0 {
		s, err := commands(*scene)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		fmt.Println(s)
		return
	}
	if *printOnly || flag.NArg() != 1 || *threshold < 1 {
		fmt.Fprintln(os.Stderr, "usage: greencheck [-scene pan|fixed|corridor] [-threshold N] [-strict] (-commands | CAPTURE_DIR)")
		os.Exit(2)
	}
	rows, err := series(flag.Arg(0), *scene)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	flagged, err := report(os.Stdout, rows, *threshold)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if flagged && *strict {
		os.Exit(1)
	}
}
