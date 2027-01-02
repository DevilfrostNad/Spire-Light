package main

import (
	"context"
	"errors"
	"maps"
	"spirelight/benchmark"
	"spirelight/discover"
	"strings"
	"testing"
)

func TestQualityProfilesUseSameSceneAndIsolatedSettings(t *testing.T) {
	for _, aa := range []string{"4", "fsr_balanced", "taa"} {
		initial := discover.Settings("balanced")
		for k, v := range map[string]string{"display.msaa": aa, "display.ao_strength": "0.75", "display.pbr_specular": "1.25", "display.frame_limit": "40", "display.size": "1600x900", "display.frame_gen": "off", "display.lighting": "baked", "display.rt_gi": "true", "display.grass": "false", "display.pbr": "false", "game.combat_mode": "ja", "install.ja": "GameData"} {
			initial[k] = v
		}
		s := session{settings: maps.Clone(initial)}
		s.p.Preset = "balanced"
		s.p.MergeTransparency = true
		s.p.Russian = true
		var count, pct int
		progress := func(n int, msg string) {
			if n < pct || n > 100 || msg == "" {
				t.Fatal(n, msg)
			}
			pct = n
		}
		got, err := s.compareQuality(context.Background(), benchmark.Taris, progress, func(c session, ctx context.Context, scene benchmark.Scene, f func(int, string)) (benchmark.Result, error) {
			key := qualityTiers[count].key
			target := discover.Settings(key)
			want := maps.Clone(initial)
			for k, v := range target {
				if v != discover.Settings("lite")[k] || v != discover.Settings("high")[k] {
					want[k] = v
				}
			}
			if !maps.Equal(c.settings, want) || c.p.Preset != key || !c.p.MergeTransparency || !c.p.Russian || scene != benchmark.Taris || ctx.Err() != nil {
				t.Fatal(key, c.settings, want)
			}
			c.settings["game.combat_mode"] = "changed"
			count++
			f(0, "test")
			f(100, "test")
			return benchmark.Result{Scene: scene, FPS: float64(count * 30), Size: "1600x900", BakedFallback: true}, nil
		})
		if err != nil || count != 3 || pct != 100 || !maps.Equal(initial, s.settings) || s.p.Preset != "balanced" {
			t.Fatal(count, err, pct)
		}
		for _, part := range []string{"Тарис", "1600×900", "90,0 FPS", "без дополнительных карт"} {
			if !strings.Contains(got.summary(60), part) {
				t.Fatal(got.summary(60))
			}
		}
		s.applyQuality("unsupported")
		if !maps.Equal(initial, s.settings) || s.p.Preset != "balanced" {
			t.Fatal("invalid key")
		}
	}
}

func TestFrameTargetText(t *testing.T) {
	expected := map[int]string{30: "33,33", 40: "25,00", 60: "16,67", 90: "11,11", 120: "8,33"}
	for _, fps := range fpsTargets {
		budget := frameBudget(fps)
		if expected[fps] == "" || !strings.Contains(budget, expected[fps]+" мс для 95") || !strings.Contains(budget, "99 %") {
			t.Fatal(fps, budget)
		}
		r := benchmark.Result{Scene: benchmark.Cantina, Size: "1600x900"}
		for _, text := range []string{(qualityResults{r, r, r}).summary(fps), routeSummary([]benchmark.QualityRun{{Tier: 2, Result: r, Pass: true}}, fps)} {
			if !strings.Contains(text, budget) {
				t.Fatal(fps, text)
			}
		}
		delete(expected, fps)
	}
	if len(expected) != 0 {
		t.Fatal(expected)
	}
}

func TestRouteSummaryShowsMissedFrameBudget(t *testing.T) {
	r := benchmark.Result{Scene: benchmark.Cantina, Size: "3440x1440", FPS: 63.3, P95MS: 18.37, P99MS: 19.86}
	text := routeSummary([]benchmark.QualityRun{{Tier: 0, Result: r}}, 60)
	for _, part := range []string{"3440×1440", "Лёгкая", "Кантина", "63,3 FPS", "18,37 / 19,86 мс", "ниже цели"} {
		if !strings.Contains(text, part) {
			t.Fatal(text)
		}
	}
}

func TestQualityRejectsInterruptedBatch(t *testing.T) {
	for _, stop := range []int{0, 1, 2, 3} {
		ctx, cancel := context.WithCancel(context.Background())
		initial := discover.Settings("lite")
		s := session{settings: maps.Clone(initial)}
		s.p.Preset = "lite"
		calls := 0
		if stop == 0 {
			cancel()
		}
		sentinel := errors.New("bad run")
		got, err := s.compareQuality(ctx, benchmark.Cantina, func(int, string) {}, func(c session, _ context.Context, _ benchmark.Scene, _ func(int, string)) (benchmark.Result, error) {
			calls++
			if calls == stop {
				if stop == 2 {
					return benchmark.Result{}, sentinel
				}
				cancel()
			}
			return benchmark.Result{FPS: 90}, nil
		})
		cancel()
		expected := error(context.Canceled)
		if stop == 2 {
			expected = sentinel
		}
		if calls != stop || !errors.Is(err, expected) || got != (qualityResults{}) || !maps.Equal(s.settings, initial) || s.p.Preset != "lite" {
			t.Fatal(calls, err, got)
		}
	}
}
