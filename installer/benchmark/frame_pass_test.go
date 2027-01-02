package benchmark

import (
	"maps"
	"slices"
	"testing"
)

func TestFramePassIsolation(t *testing.T) {
	cfg := fixture(t, "corridor")
	cfg.Scene = EndarSpire
	cfg.Settings = map[string]string{"display.msaa": "fsr_quality", "display.frame_limit": "60", "display.frame_gen": "fsr3", "display.mode": "borderless", "display.vsync": "true", "game.autosave": "true", "pad.curve": "linear"}
	original := maps.Clone(cfg.Settings)
	var before map[string]string
	for _, pass := range []FramePass{Offscreen, WindowBase, WindowGenerated} {
		cfg.Pass = pass
		opts, err := cfg.settings()
		if err != nil {
			t.Fatal(err)
		}
		args := cfg.arguments(opts["display.size"])
		if slices.Contains(args, "--headless") != (pass == Offscreen) {
			t.Fatal(pass, args)
		}
		if (opts["display.frame_gen"] == "fsr3") != (pass == WindowGenerated) || opts["display.mode"] != "window" || opts["display.frame_limit"] != "0" || opts["display.vsync"] != "false" || opts["game.autosave"] != "false" || opts["pad.curve"] != "" {
			t.Fatal(pass, opts)
		}
		delete(opts, "display.frame_gen")
		if before != nil && !maps.Equal(before, opts) {
			t.Fatal(pass, opts)
		}
		before = opts
	}
	if !maps.Equal(cfg.Settings, original) {
		t.Fatal("changed user preferences")
	}
	cfg.Pass = WindowBase
	cfg.Scene = Smoke
	if _, err := cfg.settings(); err == nil {
		t.Fatal("accepted smoke")
	}
	cfg.Scene = EndarSpire
	for _, aa := range []string{"1", "2", "4", "", "unknown"} {
		cfg.Settings["display.msaa"] = aa
		if _, err := cfg.settings(); err == nil {
			t.Fatalf("accepted %q", aa)
		}
	}
}
