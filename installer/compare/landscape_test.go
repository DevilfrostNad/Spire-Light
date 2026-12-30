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
	want := []string{"--profile", filepath.Join(work, "profile.toml"), "--lighting", "enhanced", "play", "--stage", "danm14aa", "--headless", "--size", "1280x720", "--cmds", landscapeScript}
	if !slices.Equal(os.Args[1:], want) || os.Getenv("KJK_SAVES") != filepath.Join(work, "saves") || os.Getenv("KJK_JA") != "" {
		return 17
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
		state := fmt.Sprintf(`{"frame":%d,"facts":{"sim":{"module":"danm14aa","tick":%d,"hash":"abc"},"pipelines":{"failed":0},"photo":{"on":%t,"hide_own":%t,"speed":"Stopped"}}}`, i+1, tick, held, held)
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
				state = strings.Replace(state, "danm14aa", "end_m01aa", 1)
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
