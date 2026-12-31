package main

import (
	"context"
	"errors"
	"maps"
	"strings"
	"testing"

	"spirelight/benchmark"
)

func reflectionResult(on bool) benchmark.Result {
	return benchmark.Result{
		Scene: benchmark.Manaan, WaterActive: true, WaterSSR: true, ReflectionSample: true,
		Size: "1280x720", RaysRequested: true, RaysActive: true, ReflectionsRequested: on,
		MeanMS: 10, FPS: 100, P95MS: 13, TrackedBytes: 16 << 20,
	}
}

func TestReflectionHint(t *testing.T) {
	for k, want := range map[string]string{"off": "включите отражения", "half": "в половинном разрешении", "full": "в полном разрешении"} {
		if got := reflectionHint(k); !strings.Contains(got, want) {
			t.Errorf("%s: %s", k, got)
		}
	}
}

func TestReflectionSeries(t *testing.T) {
	original := session{settings: map[string]string{
		"display.lighting": "classic", "display.msaa": "4", "display.frame_gen": "on",
		"display.shadows": "low", "display.rt_direct": "all", "display.rt_gi": "true", "display.ssr": "off",
		"display.size": "1280x720", "game.combat_mode": "ja", "display.rt_reflections": "true",
	}}
	saved := maps.Clone(original.settings)
	var calls, last int
	progress := func(n int, detail string) {
		if n < last || n > 100 || strings.Count(detail, "Манаан") != 1 {
			t.Fatalf("bad progress %d %q", n, detail)
		}
		last = n
	}
	var start map[string]string
	res, err := timeReflections(context.Background(), original, progress, func(s session, ctx context.Context, scene benchmark.Scene, p func(int, string)) (benchmark.Result, error) {
		on := calls == 1 || calls == 2
		cfg := s.settings
		if scene != benchmark.Manaan || cfg["display.rt_reflections"] != choose(on, "true", "false") ||
			cfg["display.rt_direct"] != "off" || cfg["display.rt_gi"] != "false" || cfg["display.ssr"] != "full" ||
			cfg["display.msaa"] != "taa" || cfg["display.frame_gen"] != "off" || cfg["display.shadows"] != "ultra" ||
			cfg["display.lighting"] != "enhanced" || cfg["display.water"] != "enhanced" ||
			cfg["display.size"] != "1280x720" || cfg["game.combat_mode"] != "ja" {
			t.Fatalf("wrong reflection configuration %d", calls)
		}
		delete(cfg, "display.rt_reflections")
		if calls == 0 {
			start = maps.Clone(cfg)
		} else if !maps.Equal(cfg, start) {
			t.Fatal("unrelated change between samples")
		}
		cfg["display.size"] = "test-only"
		r := reflectionResult(on)
		r.MeanMS = []float64{10, 11, 12, 14}[calls]
		p(10, "Манаан · Загрузка · 1280x720")
		p(100, "done")
		calls++
		return r, nil
	})
	testOK(t, err)
	if calls != 4 || last != 100 || !maps.Equal(saved, original.settings) {
		t.Fatal(calls, last)
	}
	for _, want := range []string{"1280×720", "первой паре 1,00 мс, во второй -2,00 мс", "13,00 мс", "16,00 МиБ", "часть видеопамяти"} {
		if !strings.Contains(res.String(), want) {
			t.Error("missing", want)
		}
	}
}

func TestReflectionSeriesStopsOnUnconfirmedResult(t *testing.T) {
	for _, fault := range []string{"rays", "size", "ssr", "water", "sample", "guard", "mode", "cancel", "failure"} {
		t.Run(fault, func(t *testing.T) {
			ctx, stop := context.WithCancel(context.Background())
			defer stop()
			count := 0
			s := session{settings: map[string]string{}}
			out, err := timeReflections(ctx, s, nil, func(_ session, _ context.Context, _ benchmark.Scene, _ func(int, string)) (benchmark.Result, error) {
				count++
				r := reflectionResult(count == 2)
				if count == 2 {
					switch fault {
					case "rays":
						r.RaysActive = false
					case "size":
						r.Size = "1920x1080"
					case "ssr":
						r.WaterSSR = false
					case "water":
						r.WaterActive = false
					case "sample":
						r.ReflectionSample = false
					case "guard":
						r.GuardTransparency = true
					case "mode":
						r.ReflectionsRequested = false
					case "cancel":
						stop()
					case "failure":
						return r, errors.New("test error")
					}
				}
				return r, nil
			})
			if count != 2 || err == nil || out != (reflectionSeries{}) || fault == "cancel" && !errors.Is(err, context.Canceled) {
				t.Fatalf("bad partial series %d %v", count, err)
			}
		})
	}
}
