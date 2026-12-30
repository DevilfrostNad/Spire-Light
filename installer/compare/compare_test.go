package compare

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// Re-execute this test as KJK. No game, third-party model, GPU or browser.
func TestMain(m *testing.M) {
	if mode := os.Getenv("SPIRE_FAKE_PORTRAIT"); mode != "" && len(os.Args) > 1 && os.Args[1] == "--profile" {
		os.Exit(fake(mode))
	}
	os.Exit(m.Run())
}

var portraitNames = []string{"n_traskh.mdl", "n_traskh.mdx", "n_repsold01.tga", "n_repsold01_n.tpc", "n_repsold01_rm.tga", "n_repsold01_h.tpc", "n_repsold01_e.tpc"}

func fake(mode string) int {
	work, err := os.Getwd()
	if err != nil {
		return 1
	}
	after := filepath.Base(work) == "after"
	calibration := filepath.Base(work) == "calibration"
	if !after && !calibration && filepath.Base(work) != "before" {
		return 2
	}
	script := "wait world; tick 375; anim 3; camera 4.014222 2.271760 2.630000 195.000000 -4 36; wait 1500ms; wait 60f; dump start; screenshot portrait; dump end; quit"
	if calibration {
		script = "wait world; tick 375; anim 3; wait 1500ms; wait 60f; dump start; quit"
	}
	want := []string{"--profile", filepath.Join(work, "profile.toml"), "--lighting", "enhanced", "play", "--stage", "end_m01aa", "--body", "n_repsold", "--head", "n_traskh", "--walk", "--moves", "12s yaw 0", "--headless", "--size", "1280x720", "--cmds", script}
	if !slices.Equal(os.Args[1:], want) {
		return 3
	}
	base := os.Getenv("SPIRE_FAKE_DIR")
	geometry := "off"
	if after && mode != "pack" {
		geometry = "on"
	}
	for key, val := range map[string]string{
		"HOME": filepath.Join(work, "home"), "STORE": filepath.Join(work, "store"), "SAVES": filepath.Join(work, "saves"),
		"SETTINGS": filepath.Join(work, "settings.json"), "NO_JA": "1", "JA": "", "MUTE": "1", "MOVIES": "0", "NO_SPLASH": "1",
		"KOTOR1": filepath.Join(base, "KOTOR I"), "KOTOR2": filepath.Join(base, "KOTOR II"), "SIDE_CAM": "",
		"SPIRE_MODELS": geometry, "PERF": "", "SIDE_CAM_FOE": "", "ANIM_HOLD": "",
	} {
		if !strings.EqualFold(os.Getenv("KJK_"+key), val) {
			return 4
		}
	}
	var values map[string]string
	if data, e := os.ReadFile("settings.json"); e != nil || json.Unmarshal(data, &values) != nil {
		return 5
	}
	for k, v := range map[string]string{"display.size": "1280x720", "display.pbr": "true", "display.lighting": "enhanced",
		"display.frame_gen": "off", "display.shadows": "high", "game.autosave": "false", "game.combat_mode": "kjk.kotor.classic_rtwp", "mods.profile.k1": "", "install.ja": ""} {
		if values[k] != v {
			return 6
		}
	}
	contents := profile
	if after && (mode == "pack" || mode == "both") {
		contents += layer
		list, err := os.ReadDir(filepath.Join("assets", "Override"))
		if err != nil || len(list) != len(portraitNames) {
			return 7
		}
		for _, e := range list {
			if !slices.Contains(portraitNames, e.Name()) {
				return 8
			}
		}
	} else if _, err := os.Lstat("assets"); !os.IsNotExist(err) {
		return 9
	}
	if data, e := os.ReadFile("profile.toml"); e != nil || string(data) != contents || strings.Count(contents, "enabled = false") != 2 {
		return 10
	}
	if mode == "hang" {
		time.Sleep(10 * time.Second)
		return 11
	}
	if mode == "skip" {
		fmt.Fprintln(os.Stderr, "its mods are left out")
	}
	dir := filepath.Join("home", "logs", "session")
	if after {
		dir = filepath.Join("kjk-artifacts", "runs", "session")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return 12
	}
	if geometry == "on" && mode != "none" {
		if err := os.WriteFile(filepath.Join(dir, "kjk.log"), []byte("Spire Light N_RepSold/N_TraskH added vertices: face=35 hair=0 cloth=0"), 0600); err != nil {
			return 13
		}
	}
	state := `{"facts":{"sim":{"module":"END_M01AA","tick":375,"hash":"01234"},"play":{"soles_m":[3,2,1],"view":[0,0,0]}}}`
	if mode == "desync" && after {
		state = strings.Replace(state, "01234", "51849", 1)
	}
	for _, name := range []string{"start.json", "end.json"} {
		if mode == "move" && name == "end.json" {
			state = strings.Replace(state, "3,2,1", "3,2,2", 1)
		}
		if os.WriteFile(filepath.Join(dir, name), []byte(state), 0600) != nil {
			return 14
		}
	}
	if calibration {
		return 0
	}
	img := image.NewGray(image.Rect(0, 0, 1280, 720))
	img.SetGray(640, 350, color.Gray{Y: 45})
	if after && mode != "same" {
		img.SetGray(640, 355, color.Gray{Y: 125})
	}
	var buf bytes.Buffer
	if png.Encode(&buf, img) != nil {
		return 15
	}
	if mode == "truncated" {
		buf.Truncate(buf.Len() - 4)
	}
	if os.WriteFile(filepath.Join(dir, "portrait.png"), buf.Bytes(), 0600) != nil {
		return 16
	}
	return 0
}

func file(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func fixture(t *testing.T, mode string) Config {
	t.Helper()
	base := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cfg := Config{
		Root: filepath.Join(base, "Новая игра"), Exe: exe, K1: filepath.Join(base, "KOTOR I"), K2: filepath.Join(base, "KOTOR II"),
		Geometry: mode != "pack", Settings: map[string]string{"display.shadows": "high", "display.lighting": "baked", "display.pbr": "false", "mods.profile.k1": "user", "install.ja": "unwanted"},
	}
	for _, name := range []string{"dialog.tlk", "chitin.key", "modules/end_m01aa.rim"} {
		file(t, filepath.Join(cfg.K1, name), []byte("game"))
	}
	file(t, filepath.Join(cfg.K2, "dialog.tlk"), []byte("game"))
	file(t, filepath.Join(cfg.Root, "User", "settings.json"), []byte("kept"))
	t.Setenv("SPIRE_FAKE_PORTRAIT", mode)
	t.Setenv("SPIRE_FAKE_DIR", base)
	for _, key := range []string{"KJK_PERF", "KJK_SIDE_CAM_FOE", "KJK_ANIM_HOLD", "KJK_JA", "KJK_HOME", "KJK_SAVES", "KJK_KOTOR1", "KJK_STORE"} {
		t.Setenv(key, "old")
	}
	return cfg
}

func withPack(t *testing.T, c *Config, names ...string) {
	t.Helper()
	c.Pack = filepath.Join(c.Root, "User", "Characters")
	var files []map[string]any
	for _, name := range names {
		data := []byte(name)
		file(t, filepath.Join(c.Pack, "Override", name), data)
		files = append(files, map[string]any{"name": name, "size": len(data), "source": "test", "sha256": fmt.Sprintf("%x", sha256.Sum256(data))})
	}
	manifest, _ := json.Marshal(map[string]any{"schema": 1, "game": "k1", "files": files})
	file(t, filepath.Join(c.Pack, "spire-manifest.json"), manifest)
	file(t, filepath.Join(c.Pack, "mod.toml"), []byte("must not be copied"))
}

func TestRun(t *testing.T) {
	for _, mode := range []string{"geometry", "pack", "both"} {
		t.Run(mode, func(t *testing.T) {
			c := fixture(t, mode)
			if mode != "geometry" {
				withPack(t, &c, append(slices.Clone(portraitNames), "p_carthh.tpc", "n_repsold_f01.tga")...)
			}
			pct := -1
			path, err := Run(context.Background(), c, func(p int, status string) {
				if p < pct || status == "" {
					t.Fatal(p, status)
				}
				pct = p
			})
			if err != nil {
				t.Fatal(err)
			}
			dir := filepath.Join(c.Root, "User", "Comparisons")
			entries, err := os.ReadDir(dir)
			if err != nil || len(entries) != 1 || filepath.Dir(filepath.Dir(path)) != dir || pct != 100 {
				t.Fatal(entries, path, pct, err)
			}
			page, err := os.ReadFile(path)
			if err != nil || bytes.Count(page, []byte("data:image/png;base64,")) != 2 || bytes.Contains(page, []byte("{{")) || bytes.Contains(page, []byte("http://")) || bytes.Contains(page, []byte("https://")) || bytes.Contains(page, []byte(c.Root)) || !bytes.Contains(page, []byte("slider.oninput")) {
				t.Fatal("broken comparison", err)
			}
			if data, err := os.ReadFile(filepath.Join(c.Root, "User", "settings.json")); err != nil || string(data) != "kept" || c.Settings["display.pbr"] != "false" {
				t.Fatal("session changed")
			}
		})
	}
}

func TestRefusals(t *testing.T) {
	for _, mode := range []string{"same", "none", "desync", "move", "truncated", "skip", "hang", "missing", "hash", "nohead", "orphan", "modified"} {
		t.Run(mode, func(t *testing.T) {
			c := fixture(t, mode)
			ctx := context.Background()
			switch mode {
			case "hang":
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, 150*time.Millisecond)
				defer cancel()
			case "missing":
				c.Geometry = false
				withPack(t, &c, "p_carthh.tpc", "n_repsold_f01.tga")
			case "hash":
				withPack(t, &c, "n_traskh.tpc")
				file(t, filepath.Join(c.Pack, "Override", "n_traskh.tpc"), []byte("XXXXXXXXXXXX"))
			case "nohead":
				withPack(t, &c, "n_traskh.mdl")
			case "orphan":
				withPack(t, &c, "n_repsold01_rm.tga")
			case "modified":
				file(t, filepath.Join(c.K1, "modules", "end_m01aa.mod"), []byte("mod"))
			}
			path, err := Run(ctx, c, nil)
			if path != "" || err == nil {
				t.Fatal("invalid result accepted", path)
			}
			switch mode {
			case "hang":
				if !errors.Is(err, context.DeadlineExceeded) {
					t.Fatal(err)
				}
			case "orphan":
				if !strings.Contains(err.Error(), "базовая") {
					t.Fatal(err)
				}
			case "same":
				if !strings.Contains(err.Error(), "совпадают") {
					t.Fatal(err)
				}
			case "missing":
				if !strings.Contains(err.Error(), "форму") {
					t.Fatal(err)
				}
			}
			entries, _ := os.ReadDir(filepath.Join(c.Root, "User", "Comparisons"))
			if len(entries) != 0 {
				t.Fatal("retained scratch data", entries)
			}
		})
	}
}

func TestLinks(t *testing.T) {
	c := fixture(t, "geometry")
	target := t.TempDir()
	if err := os.Symlink(target, filepath.Join(c.Root, "User", "Comparisons")); err != nil {
		t.Skip(err)
	}
	if _, err := Run(context.Background(), c, nil); err == nil {
		t.Fatal("output link accepted")
	}
	if files, _ := os.ReadDir(target); len(files) > 0 {
		t.Fatal("wrote through link")
	}
}

func TestPortraitFile(t *testing.T) {
	for _, valid := range append(slices.Clone(portraitNames), "N_RepSold.MDL", "n_traskh_h.tpc", "n_traskh_rm.tga", "n_repsold01_e.txi") {
		if !IsPortraitAsset(valid) {
			t.Error(valid)
		}
	}
	for _, invalid := range []string{"n_traskh.exe", "n_traskh.ncs", "n_repsold_f.mdl", "n_repsoldh.tpc", "n_repsold02.tga", "Override/n_repsold.mdl", "../n_traskh.mdx"} {
		if IsPortraitAsset(invalid) {
			t.Error(invalid)
		}
	}
}
