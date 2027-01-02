package benchmark

import (
	"context"
	"errors"
	"slices"
	"testing"
)

func TestInvalidTargetBeforeMeasurement(t *testing.T) {
	r := atTargetFPS(60)
	for _, fps := range []int{-1, 0, 29, 45, 59, 61, 100, 144} {
		if ok, err := r.MeetsFPS(fps); ok || err == nil {
			t.Fatal(fps, ok, err)
		}
		if best, err := RecommendFPS([3]Result{r, r, r}, fps); best != -1 || err == nil {
			t.Fatal(fps, best, err)
		}
		// Neither callback may be reached on an unsupported target.
		if runs, best, err := RouteFPS(context.Background(), fps, nil, nil); runs != nil || best != -1 || err == nil {
			t.Fatal(fps, runs, best, err)
		}
	}
}

func TestRouteFPSEarlyExit(t *testing.T) {
	for _, fps := range []int{30, 40, 60, 90, 120} {
		runs, best, err := RouteFPS(context.Background(), fps, func(tier int, scene Scene, _ func(int)) (Result, error) {
			r := atTargetFPS(fps)
			r.Scene = scene
			if tier == 2 {
				r.P95MS += 0.01 // Keep p95 below the hitch cutoff even at 30 FPS.
			}
			return r, nil
		}, func(int) {})
		if err != nil || best != 1 || len(runs) != 4 || runs[0].Pass || runs[0].Tier != 2 || runs[0].Result.Scene != Cantina {
			t.Fatal(fps, runs, best, err)
		}
		for i, scene := range []Scene{Cantina, Dantooine, Manaan} {
			if run := runs[i+1]; run.Tier != 1 || !run.Pass || run.Result.Scene != scene {
				t.Fatal(fps, run)
			}
		}
	}
}

func TestRoute60RequiresEveryScene(t *testing.T) {
	for _, tc := range []struct {
		misses []int
		want   int
		tiers  []int
		scenes []Scene
	}{
		{nil, 2, []int{2, 2, 2}, []Scene{Cantina, Dantooine, Manaan}},
		{[]int{1}, 1, []int{2, 2, 1, 1, 1}, []Scene{Cantina, Dantooine, Cantina, Dantooine, Manaan}},
		{[]int{0, 3}, 0, []int{2, 1, 1, 1, 0, 0, 0}, []Scene{Cantina, Cantina, Dantooine, Manaan, Cantina, Dantooine, Manaan}},
		{[]int{0, 1, 2}, -1, []int{2, 1, 0}, []Scene{Cantina, Cantina, Cantina}},
	} {
		var tiers []int
		var scenes []Scene
		last := 0
		runs, best, err := Route60(context.Background(), func(tier int, scene Scene, report func(int)) (Result, error) {
			r := qualitySample(600, 8000)
			r.Scene = scene
			if slices.Contains(tc.misses, len(tiers)) {
				r.P99MS = 34
				r.Hitches = 7
			}
			tiers = append(tiers, tier)
			scenes = append(scenes, scene)
			report(-1)
			report(50)
			report(110)
			return r, nil
		}, func(p int) {
			if p < last || p > 100 {
				t.Fatal(p, last)
			}
			last = p
		})
		if err != nil || best != tc.want || !slices.Equal(tiers, tc.tiers) || !slices.Equal(scenes, tc.scenes) || len(runs) != len(tiers) || last != 100 {
			t.Fatal(tiers, scenes, last, best, err)
		}
		for i, r := range runs {
			if r.Pass == slices.Contains(tc.misses, i) || r.Tier != tiers[i] || r.Result.Scene != scenes[i] {
				t.Fatal(i, r)
			}
		}
	}
}

func TestRoute60NeverDowngradesOnInvalidInput(t *testing.T) {
	for _, fail := range []string{"scene", "interval", "framegen", "size", "fsr", "light", "cancel", "launch", "pre-cancel"} {
		ctx, cancel := context.WithCancel(context.Background())
		if fail == "pre-cancel" {
			cancel()
		}
		sentinel := errors.New("aborted")
		calls := 0
		runs, best, err := Route60(ctx, func(tier int, scene Scene, _ func(int)) (Result, error) {
			calls++
			r := qualitySample(600, 8000)
			r.Scene = scene
			if calls == 2 {
				switch fail {
				case "scene":
					r.Scene = Manaan
				case "interval":
					r.Samples = 5
				case "framegen":
					r.measuredSize = ""
				case "size":
					r.Size, r.measuredSize = "1600x900", "1600x900"
				case "fsr":
					r.FSRRequested, r.FSRReady = true, true
				case "light":
					r.BakedFallback = true
				case "cancel":
					cancel()
				case "launch":
					return Result{}, sentinel
				}
			}
			return r, nil
		}, func(int) {})
		cancel()
		if err == nil || runs != nil || best != -1 || fail == "pre-cancel" && calls != 0 || fail != "pre-cancel" && calls != 2 || fail == "launch" && !errors.Is(err, sentinel) || fail == "cancel" && !errors.Is(err, context.Canceled) {
			t.Fatal(fail, runs, best, err, calls)
		}
	}
}
