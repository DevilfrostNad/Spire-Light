package main

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The tick is relative to the player's campaign history. Do not prescribe
// an absolute tick from a different save.
func timingScript(scene string, tick int) (string, error) {
	if tick <= 0 {
		return "", fmt.Errorf("set -tick to a positive simulation tick for this save")
	}
	start, release := "wait world; ", ""
	switch scene {
	case "cost":
		pan, err := commands("pan")
		if err != nil {
			return "", err
		}
		var found bool
		start, _, found = strings.Cut(pan, "wait 116ms;")
		if !found || !strings.HasSuffix(start, "ui keys up all; ") {
			return "", fmt.Errorf("bridge entry recipe changed")
		}
		release = "ui mouse up left; "
	case "replay":
	default:
		return "", fmt.Errorf("choose cost or replay")
	}
	return fmt.Sprintf("%stick %d; %s", start, tick, release) +
		"camera 29.5 142.6 1.65 90 -3 76; wait 6s; dump focus1; wait 8s; dump last1; screenshot fight; " +
		"camera 34.95 159.05 1.57 100 -1 74; wait 5s; dump focus2; wait 8s; dump last2; screenshot glass; quit", nil
}

type timingDump struct {
	Frame   int
	Elapsed int `json:"elapsed_ms"`
	Facts   struct {
		Sim struct {
			Module        string
			Tick          int
			Hash          string
			Source        string
			ReplayMatched *bool `json:"replay_matched"`
		}
		Blades int
		Ends   []blade `json:"blade_ends"`
		Light  struct {
			Active, Enabled *bool
			Blades          int
			Quality         string
		} `json:"spire_volumetrics"`
		RTWP struct {
			Me struct {
				InCombat bool `json:"sim_in_combat"`
				Weapon   struct {
					Lit   bool `json:"saber_lit"`
					Drawn bool
					Shown []string
				}
			}
		}
		Duel      struct{ Rules string }
		Pipelines struct {
			Failed  *int
			Waiting *int
			Total   int
		}
		Particles []struct {
			Samples int
			Effects string
			Half    *int    `json:"half_res_particles"`
			Pixels  float64 `json:"view_pixels"`
			Quads   *int
		} `json:"level_particles"`
		Vitals struct {
			Frames int
			Draws  struct {
				Mean float64
				N    int
			} `json:"transparent_draws"`
			Time struct{ P50, P95 float64 } `json:"frame_ms"`
		}
	}
}

func readTiming(dir, name string, dst any) error {
	f, err := os.Open(filepath.Join(dir, name+".json"))
	if err != nil {
		return err
	}
	defer f.Close()
	return json.NewDecoder(io.LimitReader(f, 16<<20)).Decode(dst)
}

var stateHash = regexp.MustCompile("^[a-f0-9]{64}$")

func measure(dir, scene string, tick int) ([][6]string, error) {
	var manifest struct {
		Headless bool
		Script   string
	}
	if err := readTiming(dir, "manifest", &manifest); err != nil {
		return nil, err
	}
	want, err := timingScript(scene, tick)
	if err != nil {
		return nil, err
	}
	if !manifest.Headless || manifest.Script != want {
		return nil, fmt.Errorf("unexpected camera sequence or tick")
	}
	var rows [][6]string
	state := ""
	blades := 0
	previous := 0
	for i := 1; i <= 2; i++ {
		var pair [2]timingDump
		for pos, prefix := range []string{"focus", "last"} {
			name := prefix + strconv.Itoa(i)
			if err := checkDump(dir, name, true); err != nil {
				return nil, err
			}
			if err := readTiming(dir, name, &pair[pos]); err != nil {
				return nil, err
			}
			d := pair[pos]
			f := d.Facts
			if scene == "replay" && (f.Sim.Source != "replay" || f.Sim.ReplayMatched != nil && !*f.Sim.ReplayMatched) {
				return nil, fmt.Errorf("%s: check input replay", name)
			}
			if state == "" {
				state = f.Sim.Hash
				blades = f.Blades
			}
			// The scene counter also includes other combatants' blades.
			weapon := f.RTWP.Me.Weapon
			if !weapon.Drawn || !slices.Equal(weapon.Shown, []string{"w_shortswrd_001", "w_lngswrd_001"}) {
				return nil, fmt.Errorf("%s: check the player’s short and long swords", name)
			}
			if d.Frame <= 0 || d.Elapsed <= previous || f.Sim.Tick != tick || state != f.Sim.Hash || !stateHash.MatchString(state) ||
				f.Blades < 2 || f.Blades != blades || f.Duel.Rules != "ja" || f.Pipelines.Waiting == nil || *f.Pipelines.Waiting != 0 || f.Pipelines.Total < 1 {
				return nil, fmt.Errorf("%s: check frozen state, dual blades, JA and pipelines", name)
			}
			previous = d.Elapsed
			if len(f.Particles) != 1 {
				return nil, fmt.Errorf("%s: expected one particle view", name)
			}
			p := f.Particles[0]
			if p.Effects != "high" || p.Half == nil || *p.Half != 0 || p.Pixels != 1920*1080 || p.Quads == nil || *p.Quads <= 0 {
				return nil, fmt.Errorf("%s: require full resolution effects at 1080p", name)
			}
		}
		row, err := sampleInterval(pair[0], pair[1])
		if err != nil {
			return nil, fmt.Errorf("interval %d: %w", i, err)
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func sampleInterval(start, end timingDump) ([6]string, error) {
	frames, ms := end.Frame-start.Frame, end.Elapsed-start.Elapsed
	v := end.Facts.Vitals
	if frames < 2 || frames > 4000 || frames != v.Frames || ms < 8000 || ms > 9000 || v.Draws.N != frames || v.Draws.Mean <= 0 ||
		v.Time.P50 <= 0 || v.Time.P95 < v.Time.P50 || v.Time.P95 > float64(ms) {
		return [6]string{}, fmt.Errorf("inconsistent frame samples")
	}
	return [6]string{strconv.Itoa(frames), strconv.Itoa(ms), fmt.Sprintf("%.2f", 1000*float64(frames)/float64(ms)),
		fmt.Sprintf("%.2f", v.Time.P50), fmt.Sprintf("%.2f", v.Time.P95), fmt.Sprintf("%.2f", v.Draws.Mean)}, nil
}

func timingReport(out io.Writer, dir, scene string, tick, threshold, cluster int) (bool, error) {
	rows, err := measure(dir, scene, tick)
	if err != nil {
		return false, err
	}
	w := csv.NewWriter(out)
	w.Write([]string{"camera", "frames", "ms", "fps", "p50_ms", "p95_ms", "transparent_draws", "green", "review", "paired", "tile_x", "tile_y"})
	flagged := false
	for i, name := range []string{"fight", "glass"} {
		r, err := inspect(dir, name)
		if err != nil {
			return false, err
		}
		if r.size.X != 1920 || r.size.Y != 1080 {
			return false, fmt.Errorf("%s: expected a 1080p capture", name)
		}
		review := r.review(threshold, cluster)
		flagged = flagged || review
		row := append([]string{name}, rows[i][:]...)
		row = append(row, strconv.Itoa(r.green), strconv.FormatBool(review))
		w.Write(append(row, r.location()...))
	}
	w.Flush()
	return flagged, w.Error()
}
