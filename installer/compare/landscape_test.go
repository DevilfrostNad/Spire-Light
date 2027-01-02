package compare

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func fakeLandscape(mode, work string) int {
	scene, delay, pose := "danm14aa", "2s", ""
	want := []string{"--profile", filepath.Join(work, "profile.toml"), "--lighting", "enhanced", "play", "--stage"}
	if module, fault, walk := strings.Cut(mode, ":"); walk {
		scene, mode, delay = module, fault, "8s"
		want = append(want, scene, "--walk")
		pose = " " + map[string]string{
			"manm26aa":   "-10 -30 70 11 180 70",
			"tat_m18aa":  "38.33 364.27 38.87 6 -56 65",
			"korr_m36aa": "55.02 161.27 3.08 -8 60 61",
			"kas_m22aa":  "55.20 50.58 66.32 0 11.25 67",
			"unk_m41aa":  "56 147 25 9 135 75",
			"tar_m02ac":  "188 101 1.65 4 180 57",
		}[module]
	} else {
		want = append(want, scene)
	}
	script := "wait world; wait " + delay + "; ui photo on" + pose + "; wait 12f; ui photo hide; wait 4500ms; dump framed; screenshot landscape; wait 12f; dump taken; ui photo off; wait 1s; dump resumed; quit"
	want = append(want, "--headless", "--size", "1280x720", "--cmds", script)
	if !slices.Equal(os.Args[1:], want) || os.Getenv("KJK_JA") != "" {
		return 17
	}
	for key, path := range map[string]string{"SAVES": "saves", "HOME": "home", "STORE": "store", "SETTINGS": "settings.json"} {
		if os.Getenv("KJK_"+key) != filepath.Join(work, path) {
			return 17
		}
	}
	if mode == "ignored" {
		fmt.Fprintln(os.Stderr, "The game starts without it.")
	}
	raw, e := os.ReadFile("profile.toml")
	if e != nil || string(raw) != profile {
		return 18
	}
	raw, e = os.ReadFile("settings.json")
	var values map[string]string
	if e != nil || json.Unmarshal(raw, &values) != nil || values["game.autosave"] != "false" || values["mods.profile.k1"] != "" {
		return 19
	}
	dir := filepath.Join(work, "home", "logs", "session")
	if os.MkdirAll(dir, 0700) != nil {
		return 20
	}
	for i, key := range []string{"framed", "taken", "resumed"} {
		held := i < 2
		tick := 255
		if !held && mode != "stuck" || i == 1 && mode == "moved" {
			tick += 125
		}
		state := fmt.Sprintf(`{"frame":%d,"facts":{"sim":{"module":%q,"tick":%d,"hash":"abc"},"ui":{"hud_hidden":false},"pipelines":{"failed":0,"waiting":0},"photo":{"on":%t,"hide_own":%t,"speed":"Stopped"}}}`, i+1, scene, tick, held, held)
		switch mode {
		case key + "-waiting":
			state = strings.Replace(state, `"waiting":0`, `"waiting":1`, 1)
		case key + "-missing":
			state = strings.Replace(state, "waiting", "unknown", 1)
		case key + "-error":
			state = strings.Replace(state, `"failed":0`, `"failed":1`, 1)
		case key + "-other":
			state = strings.Replace(state, scene, "end_m01aa", 1)
		case key + "-photo":
			state = strings.Replace(state, `"on":true`, `"on":false`, 1)
		}
		if i == 1 {
			switch mode {
			case "hash":
				state = strings.Replace(state, "abc", "def", 1)
			case "failed":
				state = strings.Replace(state, "failed", "unknown", 1)
			case "shown":
				state = strings.Replace(state, `"hide_own":true`, `"hide_own":false`, 1)
			case "speed":
				state = strings.Replace(state, "Stopped", "Normal", 1)
			case "wrong":
				state = strings.Replace(state, scene, "end_m01aa", 1)
			}
		}
		if os.WriteFile(filepath.Join(dir, key+".json"), []byte(state), 0600) != nil {
			return 21
		}
	}
	var buf bytes.Buffer
	if png.Encode(&buf, image.NewGray(image.Rect(0, 0, 1280, 720))) != nil {
		return 22
	}
	if mode == "truncated" {
		buf.Truncate(buf.Len() - 4)
	}
	if os.WriteFile(filepath.Join(dir, "landscape.png"), buf.Bytes(), 0600) != nil {
		return 23
	}
	return 0
}

func TestLandscapeAt(t *testing.T) {
	for _, scene := range []string{"manm26aa", "tat_m18aa", "korr_m36aa", "kas_m22aa", "unk_m41aa", "tar_m02ac"} {
		t.Run(scene, func(t *testing.T) {
			cfg := fixture(t, scene+":resumed-waiting")
			file(t, filepath.Join(cfg.K1, "modules", scene+".rim"), []byte("test"))
			path, err := LandscapeAt(context.Background(), cfg, scene)
			dir := filepath.Join(cfg.Root, "User", "screenshots")
			if err != nil || filepath.Dir(path) != dir || !strings.HasPrefix(filepath.Base(path), "spire-") || filepath.Ext(path) != ".png" {
				t.Fatal(path, err)
			}
			if files, err := os.ReadDir(dir); err != nil || len(files) != 1 || files[0].Name() != filepath.Base(path) {
				t.Fatal(files, err)
			}
		})
	}
}

func TestLandscapeAtRejectsUnconfirmedPhoto(t *testing.T) {
	const scene = "tar_m02ac"
	for _, mode := range []string{"framed-waiting", "taken-waiting", "framed-error", "taken-error", "framed-missing",
		"taken-missing", "framed-photo", "taken-photo", "resumed-other", "stuck", "ignored", "modified"} {
		t.Run(mode, func(t *testing.T) {
			cfg := fixture(t, scene+":"+mode)
			file(t, filepath.Join(cfg.K1, "modules", scene+".rim"), []byte("test"))
			if mode == "modified" {
				file(t, filepath.Join(cfg.K1, "modules", scene+".mod"), []byte("mod"))
			}
			dir := filepath.Join(cfg.Root, "User", "screenshots")
			file(t, filepath.Join(dir, "keep.png"), []byte("kept"))
			if path, err := LandscapeAt(context.Background(), cfg, scene); err == nil || path != "" {
				t.Fatal("unexpected success", path)
			}
			if files, err := os.ReadDir(dir); err != nil || len(files) != 1 || files[0].Name() != "keep.png" {
				t.Fatal(files, err)
			}
		})
	}
}

func TestLandscapeAtWhitelist(t *testing.T) {
	cfg := fixture(t, "good")
	for _, scene := range []string{"", "end_m01aa", "danm14aa.mod", "DANM14AA", "../danm14aa", "manm26aa; quit"} {
		if path, err := LandscapeAt(context.Background(), cfg, scene); err == nil || path != "" || !strings.Contains(err.Error(), "локацию") {
			t.Fatal(scene, path, err)
		}
	}
	if _, err := os.Lstat(filepath.Join(cfg.Root, "User", "screenshots")); !os.IsNotExist(err) {
		t.Fatal("created output for unsupported scene", err)
	}
}

func TestLandscape(t *testing.T) {
	for _, mode := range []string{"good", "moved", "stuck", "hash", "failed", "shown", "speed", "wrong", "truncated", "modified", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			cfg := fixture(t, mode)
			file(t, filepath.Join(cfg.K1, "modules", "danm14aa.rim"), []byte("test"))
			if mode == "modified" {
				file(t, filepath.Join(cfg.K1, "modules", "danm14aa.mod"), []byte("mod"))
			}
			dir := filepath.Join(cfg.Root, "User", "screenshots")
			kept := filepath.Join(dir, "kjk-20261230-110057.png")
			file(t, kept, []byte("kept"))
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if mode == "cancel" {
				cancel()
			}
			path, err := Landscape(ctx, cfg)
			if mode == "cancel" && !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
			count := 1
			if mode == "good" {
				if err != nil || filepath.Dir(path) != dir || !strings.HasPrefix(filepath.Base(path), "spire-") {
					t.Fatal(path, err)
				}
				count++
			} else if err == nil || path != "" {
				t.Fatal("unexpected success", path, err)
			}
			after, err := os.ReadDir(dir)
			if err != nil || len(after) != count {
				t.Fatal(after, err)
			}
			for _, p := range []string{kept, filepath.Join(cfg.Root, "User", "settings.json")} {
				if data, err := os.ReadFile(p); err != nil || string(data) != "kept" {
					t.Fatal(p, err)
				}
			}
		})
	}
}
