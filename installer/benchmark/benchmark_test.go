package benchmark

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// Literal console protocol fixtures. Times include loading and warmup. The
// window is 401 frames in 8020 ms, not the requested minimum of 8000 ms.
const before = `{"frame":123,"elapsed_ms":7100,"facts":{"sim":{"module":"DANM14AA","tick":800},"vitals":{"frames":123,"views":{"mean":5}}}}`
const after = `{"frame":524,"elapsed_ms":15120,"facts":{"sim":{"module":"danm14aa","tick":1800},"vitals":{"frames":401,"views":{"mean":6},"frame_ms":{"p50":18.4,"p95":27.7}},"pipelines":{"failed":0}}}`

// Invoke this very test binary as a stand-in KJK process. This exercises
// real process creation, arguments, working directory, timeout and cleanup
// with no installed games, PowerShell, Python, driver or network access.
func TestMain(m *testing.M) {
	if mode := os.Getenv("SPIRE_BENCH_TEST"); mode != "" && len(os.Args) > 1 && os.Args[1] == "--profile" {
		os.Exit(fakePlayer(mode))
	}
	os.Exit(m.Run())
}

func TestWaitBeforeWarmup(t *testing.T) {
	for _, scene := range []Scene{Dantooine, EndarSpire, Cantina, Manaan, Taris} {
		c := Config{Scene: scene, AwaitPipelines: true}
		args := c.arguments(defaults)
		script := args[len(args)-1]
		if !strings.HasSuffix(script, "; wait 12f; await /pipelines/waiting == 0 15s; dump ready; wait 5s; dump start; wait 8s; dump end; quit") || strings.Count(script, "await") != 1 {
			t.Fatal(scene.Name(), script)
		}
	}
}

func fakePlayer(mode string) int {
	root := os.Getenv("SPIRE_BENCH_INPUT")
	work, err := os.Getwd()
	if err != nil || !strings.HasPrefix(filepath.Base(work), "Spire-Bench-") {
		return 10
	}
	want := []string{"--profile", filepath.Join(root, "профиль 1.toml"), "play", "--stage", "danm14aa", "--headless", "--size", "2560x1440", "--cmds", "wait world; camera 163.2 139.3 2.4 90 -5 40; dump ready; wait 5s; dump start; wait 8s; dump end; quit"}
	if mode == "corridor" || mode == "wrongScene" {
		want = []string{"--profile", filepath.Join(root, "профиль 1.toml"), "play", "--stage", "end_m01aa",
			"--walk", "--body", "pmbbl", "--head", "pmhb05", "--moves", "30s yaw 0", "--headless", "--size", "2560x1440",
			"--cmds", "wait world; camera 21.35 20.25 0.08 13 -4 38; dump ready; wait 5s; dump start; wait 8s; dump end; quit"}
	}
	if strings.HasPrefix(mode, "bay") {
		want[4] = "manm26aa"
		want[len(want)-1] = "wait world; camera 7.5 -1.5 61.3 -125 -56 55; dump ready; wait 5s; dump start; wait 8s; dump end; quit"
		dir := os.Getenv("KJK_SHADER_DIR")
		if filepath.Dir(dir) != work || os.Getenv("KJK_SPIRE_WATER_FREEZE") != "" {
			return 41
		}
		if _, err := os.Stat(filepath.Join(dir, "odyssey_water.wesl")); err != nil {
			return 42
		}
	}
	area, issue, _ := strings.Cut(mode, "-")
	if area == "street" || area == "cantina" {
		stage, camera := "tar_m02ac", "188 101 1.65 180 -4 57"
		if area == "cantina" {
			stage, camera = "tar_m02ae", "110 116.5 1.65 180 -5 75"
		}
		want = []string{"--profile", filepath.Join(root, "профиль 1.toml"), "play", "--stage", stage, "--walk", "--body", "pmbbl", "--head", "pmhb05", "--moves", "30s yaw 0", "--headless", "--size", "2560x1440",
			"--cmds", "wait world; camera " + camera + "; dump ready; wait 5s; dump start; wait 8s; dump end; quit"}
	}
	if !slices.Equal(os.Args[1:], want) {
		return 11
	}
	blend := "0"
	if mode == "corridor" || mode == "wrongScene" {
		blend = "1"
	}
	if os.Getenv("KJK_LEGACY_BLEND_MERGE") != blend {
		return 32
	}
	detail, geometry, portraits := "off", "on", "on"
	switch mode {
	case "stockHeads":
		detail, geometry = "people-stock-heads,armor", "off"
	case "stockPeople":
		detail, geometry = "people-stock-only,weapons,droids", "off"
	case "stockAll":
		detail, geometry = "people,armor,weapons,droids,stock-only", "off"
	case "stockGear":
		detail = "armor,weapons,droids,stock-only"
	case "allDetail":
		detail, geometry = "people,armor,weapons,droids", "off"
	case "equipment":
		detail = "armor,weapons"
	case "without-portraits":
		portraits = "off"
	}
	if os.Getenv("KJK_SPIRE_DETAIL") != detail || os.Getenv("KJK_SPIRE_MODELS") != geometry {
		return 21
	}
	for key, value := range map[string]string{
		"HOME": filepath.Join(work, "home"), "STORE": filepath.Join(work, "store"),
		"SAVES": filepath.Join(work, "saves"), "SETTINGS": filepath.Join(work, "settings.json"),
		"KOTOR1": filepath.Join(root, "KOTOR I"), "KOTOR2": filepath.Join(root, "KOTOR II"),
		"SPIRE_PORTRAITS": portraits, "SPIRE_GRASS": "lite", "UNCAPPED": "1", "MUTE": "1",
		"MOVIES": "0", "NO_SPLASH": "1", "ANIM_HOLD": "", "PERF": "",
	} {
		if !strings.EqualFold(os.Getenv("KJK_"+key), value) {
			return 12
		}
	}
	data, err := os.ReadFile("settings.json")
	var options map[string]string
	if err != nil || json.Unmarshal(data, &options) != nil {
		return 13
	}
	for k, v := range map[string]string{"display.shadows": "high", "game.autosave": "false", "game.combat_mode": "kjk.kotor.classic_rtwp", "display.vsync": "false", "display.size": "2560x1440", "display.frame_gen": "off", "display.frame_limit": "0", "display.lighting": "enhanced", "mods.profile.k1": "", "install.tsl": ""} {
		if options[k] != v {
			return 14
		}
	}
	if mode == "missing" {
		return 0
	}
	dir := filepath.Join("home", "logs", "20260101-000000-1")
	if mode == "checks" {
		dir = filepath.Join("kjk-artifacts", "runs", "20260101-000000-1")
	}
	if os.MkdirAll(dir, 0700) != nil {
		return 15
	}
	if os.WriteFile(filepath.Join(dir, "ready.json"), []byte("{}"), 0600) != nil {
		return 16
	}
	first, last := before, after
	if area == "street" || area == "cantina" {
		stage, other := "tar_m02ac", "tar_m02ae"
		if area == "cantina" {
			stage, other = other, stage
		}
		first = strings.Replace(first, "DANM14AA", strings.ToUpper(stage), 1)
		last = strings.Replace(last, "danm14aa", stage, 1)
		first = strings.Replace(first, `"sim":`, `"characters":{"pose_frames":110,"posed_sum":1020,"pose_ms_sum":330.5},"sim":`, 1)
		last = strings.Replace(last, `"sim":`, `"characters":{"pose_frames":511,"posed_sum":5832,"pose_ms_sum":1132.5},"sim":`, 1)
		switch issue {
		case "wrong":
			first = strings.Replace(first, strings.ToUpper(stage), other, 1)
		case "wrong-end":
			last = strings.Replace(last, stage, other, 1)
		case "absent":
			last = strings.Replace(last, `"posed_sum":5832,`, "", 1)
		case "short":
			last = strings.Replace(last, `"pose_frames":511`, `"pose_frames":510`, 1)
		case "reset":
			last = strings.Replace(last, `"pose_ms_sum":1132.5`, `"pose_ms_sum":130.5`, 1)
		}
	}
	if strings.HasPrefix(mode, "bay") {
		report := `"spire_water":{"modern_water":true,"ssr_active":true,"frozen":false},`
		first = strings.Replace(strings.Replace(first, "DANM14AA", "manm26aa", 1), `"sim":`, report+`"sim":`, 1)
		last = strings.Replace(strings.Replace(last, "danm14aa", "MANM26AA", 1), `"sim":`, report+`"sim":`, 1)
		switch mode {
		case "bay-frozen":
			first = strings.Replace(first, `"frozen":false`, `"frozen":true`, 1)
		case "bay-legacy":
			last = strings.Replace(last, report, "", 1)
		case "bay-no-ssr":
			last = strings.Replace(last, `"ssr_active":true`, `"ssr_active":false`, 1)
		case "bay-wrong":
			last = after
		}
	}
	if strings.HasPrefix(mode, "fsr-") {
		if options["display.msaa"] != "fsr_quality" {
			return 34
		}
		report := `"vram_ledger":{"total_tracked_vram_bytes":123257372},"fsr":{"state":"ready","holds_context":true,"failures":0,"fallback":null},`
		switch mode {
		case "fsr-fallback":
			report = strings.Replace(report, "null", `"taa"`, 1)
		case "fsr-errors":
			report = strings.Replace(report, `"failures":0`, `"failures":1`, 1)
		case "fsr-starting":
			report = strings.Replace(report, "ready", "starting", 1)
		case "fsr-inactive":
			report = strings.Replace(report, "true", "false", 1)
		case "fsr-legacy":
			report = ""
		}
		last = strings.Replace(after, `"sim":`, report+`"sim":`, 1)
	}
	if mode == "corridor" || mode == "wrongScene" {
		first = strings.Replace(before, "DANM14AA", "END_M01AA", 1)
		if mode == "corridor" {
			last = strings.Replace(after, "danm14aa", "end_m01aa", 1)
		}
	}
	if os.WriteFile(filepath.Join(dir, "start.json"), []byte(first), 0600) != nil {
		return 17
	}
	if mode == "hang" {
		time.Sleep(15 * time.Second)
		return 18
	}
	if mode == "partial" {
		return 0
	}
	if os.WriteFile(filepath.Join(dir, "end.json"), []byte(last), 0600) != nil {
		return 19
	}
	if mode == "crash" {
		return 20
	}
	return 0
}

func fixture(t *testing.T, mode string) Config {
	t.Helper()
	root := t.TempDir()
	scratch := t.TempDir()
	for _, key := range []string{"TMP", "TEMP", "TMPDIR"} {
		t.Setenv(key, scratch)
	}
	t.Setenv("SPIRE_BENCH_TEST", mode)
	t.Setenv("SPIRE_BENCH_INPUT", root)
	t.Setenv("KJK_SAVES", root)
	t.Setenv("KJK_ANIM_HOLD", "55")
	t.Setenv("KJK_PERF", "1")
	t.Setenv("KJK_KOTOR1", "old")
	t.Setenv("KJK_SPIRE_DETAIL", "inherited")
	t.Setenv("KJK_SPIRE_MODELS", "inherited")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	c := Config{
		Exe: exe, Profile: filepath.Join(root, "профиль 1.toml"),
		K1: filepath.Join(root, "KOTOR I"), K2: filepath.Join(root, "KOTOR II"),
		Geometry: true, Portraits: true, Grass: "lite",
		Settings: map[string]string{
			"display.size": "2560x1440", "display.shadows": "high", "game.autosave": "true",
			"display.vsync": "true", "display.frame_gen": "2x", "display.frame_limit": "30",
			"display.lighting": "baked", "mods.profile.k1": "user", "install.tsl": "old",
			"game.combat_mode": "kjk.kotor.classic_rtwp",
		},
	}
	for _, p := range []string{c.K1, c.K2} {
		if err := os.Mkdir(p, 0700); err != nil {
			t.Fatal(err)
		}
	}
	sentinels := []string{c.Profile, filepath.Join(root, "savedata"), filepath.Join(c.K1, "game"), filepath.Join(c.K2, "game")}
	for _, p := range sentinels {
		if err := os.WriteFile(p, []byte("untouched"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		for _, p := range sentinels {
			if b, err := os.ReadFile(p); err != nil || string(b) != "untouched" {
				t.Errorf("Input modified: %s (%v)", p, err)
			}
		}
		if c.Settings["display.frame_gen"] != "2x" || c.Settings["game.autosave"] != "true" || c.Settings["display.lighting"] != "baked" || os.Getenv("KJK_PERF") != "1" {
			t.Error("Settings or process environment changed")
		}
		files, err := os.ReadDir(scratch)
		if err != nil || len(files) != 0 {
			t.Errorf("Workspace was not removed: %v %v", files, err)
		}
	})
	return c
}

func TestRun(t *testing.T) {
	for _, sample := range []struct{ mode, detail string }{
		{"player", ""}, {"checks", "off"},
		{"stockHeads", "people-stock-heads,armor"},
		{"stockPeople", "people-stock-only,weapons,droids"},
		{"stockAll", "people,armor,weapons,droids,stock-only"},
		{"stockGear", "armor,weapons,droids,stock-only"},
		{"allDetail", "people,armor,weapons,droids"}, {"equipment", "armor,weapons"},
	} {
		t.Run(sample.mode, func(t *testing.T) {
			c := fixture(t, sample.mode)
			c.Detail = sample.detail
			last := -1
			r, err := Run(context.Background(), c, func(n int, label string) {
				if n <= last || n > 100 || label == "" {
					t.Errorf("Unexpected progress: %d %q", n, label)
				}
				last = n
			})
			if err != nil {
				t.Fatal(err)
			}
			expected := Result{Size: "2560x1440", Frames: 401, Samples: 401, FPS: 50, MeanMS: 20, P50MS: 18.4, P95MS: 27.7, Seconds: 8.02, BakedFallback: true}
			if r != expected || last != 100 {
				t.Fatalf("Report %#v, progress %d", r, last)
			}
			for _, s := range []string{"Дантуин", "FPS", "2560×1440", "95%", "освещение"} {
				if !strings.Contains(r.String(), s) {
					t.Errorf("Missing %q in %s", s, r.String())
				}
			}
		})
	}
}

func TestPortraitFills(t *testing.T) {
	for _, sample := range []struct {
		mode                  string
		portraits, face, hair bool
		wantFace, wantHair    bool
	}{
		{"hair-only", true, false, true, false, true},
		{"face-only", true, true, false, true, false},
		{"both-fills", true, true, true, true, true},
		{"without-portraits", false, true, true, false, false},
	} {
		t.Run(sample.mode, func(t *testing.T) {
			c := fixture(t, sample.mode)
			c.Portraits, c.Shaders.Face, c.Shaders.Hair = sample.portraits, sample.face, sample.hair
			r, err := Run(context.Background(), c, nil)
			if err != nil {
				t.Fatal(err)
			}
			report := r.String()
			if r.FaceFill != sample.wantFace || r.HairFill != sample.wantHair ||
				strings.Contains(report, "подсветка лиц") != sample.wantFace ||
				strings.Contains(report, "подсветка волос") != sample.wantHair {
				t.Fatalf("face=%v hair=%v, report %s", r.FaceFill, r.HairFill, report)
			}
		})
	}
}

func TestContinuousDepth(t *testing.T) {
	var a, b depthStats
	a.Coverage = "full"
	b.Coverage = "full"
	f, g, n, m := 145, 546, 21, 21
	a.Frames.Full, a.Frames.None = &f, &n
	b.Frames.Full, b.Frames.None = &g, &m
	if !fullDepth(a, b, 401) || fullDepth(a, b, 400) || fullDepth(b, a, 401) {
		t.Fatal("wrong interval")
	}
	m++
	if fullDepth(a, b, 401) {
		t.Fatal("missed disabled prepass")
	}
	m--
	a.Frames.None = nil
	if fullDepth(a, b, 401) {
		t.Fatal("missing counters")
	}
}

func TestAcademyProfile(t *testing.T) {
	c := fixture(t, "street")
	c.Scene = Taris
	c.Settings["game.combat_mode"] = "ja"
	c.Settings["game.saber_rules"] = "ja"
	c.Settings["install.ja"] = "custom"
	opts, err := c.settings()
	if err != nil || opts["game.combat_mode"] != "ja" || opts["game.saber_rules"] != "ja" || opts["install.ja"] != "custom" {
		t.Fatal(opts, err)
	}
}

func TestSceneIDs(t *testing.T) {
	for id, scene := range []Scene{Dantooine, EndarSpire, Manaan, Taris, Smoke, Cantina} {
		if int(scene) != id {
			t.Errorf("%s has ID %d, want %d", scene.Name(), scene, id)
		}
	}
}

func TestTaris(t *testing.T) {
	checkPoseScene(t, Taris, "street", "Тарис")
}

func TestCantina(t *testing.T) {
	checkPoseScene(t, Cantina, "cantina", "Кантина")
}

func checkPoseScene(t *testing.T, scene Scene, area, title string) {
	t.Helper()
	for _, issue := range []string{"", "-wrong", "-wrong-end", "-absent", "-short", "-reset"} {
		mode := area + issue
		t.Run(mode, func(t *testing.T) {
			c := fixture(t, mode)
			c.Scene = scene
			r, err := Run(context.Background(), c, nil)
			if issue == "-wrong" || issue == "-wrong-end" {
				if err == nil || !strings.Contains(err.Error(), "«"+title+"»") || r != (Result{}) {
					t.Fatal("expected module mismatch", r, err)
				}
				return
			}
			if err != nil || r.Scene != scene || r.FPS != 50 || !strings.HasPrefix(r.String(), title+" · ") {
				t.Fatal(r, err)
			}
			if issue == "" {
				if r.Frames != 401 || r.PoseMS != 2 || r.Posed != 12 || !strings.Contains(r.String(), "2,00 мс на кадр") || !strings.Contains(r.String(), "поз на кадр — 12,0") {
					t.Fatal(r)
				}
			} else if r.PoseMS != 0 || r.Posed != 0 || !strings.Contains(r.String(), "не подтвердил расчёт поз") {
				t.Fatal(r)
			}
		})
	}
}

func TestManaan(t *testing.T) {
	for _, mode := range []string{"bay", "bay-frozen", "bay-legacy", "bay-no-ssr", "bay-wrong"} {
		t.Run(mode, func(t *testing.T) {
			c := fixture(t, mode)
			c.Scene = Manaan
			c.Shaders.Water = true
			t.Setenv("KJK_SPIRE_WATER_FREEZE", "1")
			r, err := Run(context.Background(), c, nil)
			if mode == "bay-wrong" {
				if err == nil || r != (Result{}) {
					t.Fatal("accepted wrong module")
				}
				return
			}
			if err != nil || r.Scene != Manaan || r.FPS != 50 || !r.WaterGuard || !strings.Contains(r.String(), "Манаан · ") || !strings.Contains(r.String(), "фильтр преломления") {
				t.Fatal(r, err)
			}
			if r.WaterActive != (mode == "bay" || mode == "bay-no-ssr") || r.WaterSSR != (mode == "bay") {
				t.Fatal(r)
			}
		})
	}
}

func TestCorridor(t *testing.T) {
	c := fixture(t, "corridor")
	c.Scene = EndarSpire
	c.MergeTransparency = true
	t.Setenv("KJK_LEGACY_BLEND_MERGE", "0")
	r, err := Run(context.Background(), c, nil)
	if err != nil || r.Scene != EndarSpire || !r.MergeTransparency || !strings.Contains(r.String(), "слои — вместе") || r.FPS != 50 || !strings.HasPrefix(r.String(), "Эндар Спайр · ") {
		t.Fatalf("corridor: %#v %v", r, err)
	}
	t.Setenv("SPIRE_BENCH_TEST", "wrongScene")
	if r, err := Run(context.Background(), c, nil); err == nil || r != (Result{}) {
		t.Fatalf("accepted a different module at the end: %#v", r)
	}
	c.Scene = 42
	if _, err := c.settings(); err == nil {
		t.Fatal("accepted unknown scene")
	}
}

func TestSubprocessFailures(t *testing.T) {
	for _, mode := range []string{"missing", "partial", "crash"} {
		t.Run(mode, func(t *testing.T) {
			r, err := Run(context.Background(), fixture(t, mode), nil)
			if err == nil || r != (Result{}) {
				t.Fatalf("%s returned %v %v", mode, r, err)
			}
			if mode == "crash" && !strings.Contains(err.Error(), "20") {
				t.Fatalf("Not the expected crash: %v", err)
			}
		})
	}
}

func TestCancellation(t *testing.T) {
	for _, mode := range []string{"before", "during", "timeout"} {
		t.Run(mode, func(t *testing.T) {
			c := fixture(t, "hang")
			deadline := 6 * time.Second
			expected := context.Canceled
			if mode == "timeout" {
				deadline = 200 * time.Millisecond
				expected = context.DeadlineExceeded
			}
			ctx, cancel := context.WithTimeout(context.Background(), deadline)
			defer cancel()
			if mode == "before" {
				cancel()
			}
			r, err := Run(ctx, c, func(n int, _ string) {
				if n == 60 && mode == "during" {
					cancel()
				}
			})
			if !errors.Is(err, expected) || r != (Result{}) {
				t.Fatalf("%s returned %v %v", mode, r, err)
			}
		})
	}
}

func TestSettings(t *testing.T) {
	c := fixture(t, "unused")
	c.Settings = map[string]string{"display.lighting": "classic", "install.ja": c.K1}
	settings, err := c.settings()
	if err != nil || settings["display.size"] != "1920x1080" || settings["display.lighting"] != "classic" || !slices.Contains(c.environment(t.TempDir()), "KJK_JA="+c.K1) {
		t.Fatalf("Unexpected defaults %v %v", settings, err)
	}
	for _, size := range []string{"{}", "0x720", "800x99999", "-1024x768", "800x600 --cmds quit"} {
		c.Settings["display.size"] = size
		if _, err := c.settings(); err == nil {
			t.Fatalf("Accepted size %q", size)
		}
	}
	c.Settings = nil
	for _, value := range []string{
		"on", "people,", "armor,armor", "off,droids", "weapons,invalid",
		"people,people-stock-heads", "people-stock-heads,people", "people-stock-heads,people-stock-heads",
		"people,people-stock-only", "people-stock-only,people", "people-stock-only,people-stock-only",
		"people-stock-heads,people-stock-only", "people-stock-only,armor,people-stock-heads",
		"stock-only", ",stock-only", "off,stock-only", "stock-only,people", "armor,stock-only,weapons",
		"people,stock-only,stock-only", "weapons,weapons,stock-only", "people-stock-heads,stock-only",
		"people-stock-only,droids,stock-only", "people,armor,stock-only,",
	} {
		other := c
		other.Detail = value
		if _, err := other.settings(); err == nil {
			t.Fatalf("Accepted invalid detail groups %q", value)
		}
	}
	for _, change := range []func(*Config){
		func(c *Config) { c.Exe = "kjk.exe" }, func(c *Config) { c.Profile = c.K1 },
		func(c *Config) { c.K2 = c.Profile }, func(c *Config) { c.Grass = "bad" },
	} {
		other := c
		change(&other)
		if _, err := other.settings(); err == nil {
			t.Fatalf("Accepted %#v", other)
		}
	}
}

func TestMeasurements(t *testing.T) {
	dir := t.TempDir()
	check := func(s string) (Result, error) {
		t.Helper()
		for name, data := range map[string]string{"start": before, "end": s} {
			if err := os.WriteFile(filepath.Join(dir, name+".json"), []byte(data), 0600); err != nil {
				t.Fatal(err)
			}
		}
		return Dantooine.readResult(dir)
	}
	for _, change := range [][2]string{
		{"danm14aa", "end_m01aa"}, {"1800", "800"}, {"524", "123"}, {"15120", "15099"}, {"15120", "0"},
		{"27.7", "4.1"}, {"18.4", "null"}, {"27.7", "1e999"}, {"401", "400"}, {`"mean":6`, `"mean":0`},
		{`"failed":0`, `"failed":1`}, {`"vitals"`, `"junk"`}, {`"elapsed_ms"`, `"old"`}, {"{", "["},
	} {
		if r, err := check(strings.Replace(after, change[0], change[1], 1)); err == nil || r != (Result{}) {
			t.Errorf("Accepted %v: %v", change, r)
		}
	}
	for _, ex := range []struct {
		extra string
		peak  float64
		count int
	}{
		{`"p99":30.0,"max":41.2,"hitches":2`, 41.2, 2},
		{`"p99":31.0,"max":33.4,"hitches":1`, 33.4, 1},
		{`"p99":30.0,"max":32.5,"hitches":0`, 32.5, 0},
		{`"p99":30.0,"max":35.0`, 0, 0},
		{`"p99":27.0,"max":30.0,"hitches":0`, 0, 0},
		{`"p99":30.0,"max":36.0,"hitches":0`, 0, 0},
		{`"p99":30.0,"max":56.0,"hitches":502`, 0, 0},
		{`"p99":30.0,"max":29.0,"hitches":0`, 0, 0},
	} {
		sample := strings.Replace(after, `"frame_ms":{`, `"resident_mb":1834.25,"frame_ms":{`+ex.extra+",", 1)
		r, err := check(sample)
		if err != nil || r.MaxMS != ex.peak || r.Hitches != ex.count || r.ResidentMiB != 1834.25 ||
			!strings.Contains(r.String(), "Оперативная память процесса") || strings.Contains(r.String(), "33,4 мс") != (ex.peak > 0) {
			t.Fatalf("frame times %s %#v %v", ex.extra, r, err)
		}
	}
	capped := strings.NewReplacer("524", "5123", "401", "4000", "18.4", "1.5", "27.7", "2.1").Replace(after)
	r, err := check(capped)
	if err != nil || r.Samples != 4000 || r.Frames != 5000 || !strings.Contains(r.String(), "последним 4000") {
		t.Fatalf("Incorrect sample window %#v %v", r, err)
	}
}

func TestRunFolder(t *testing.T) {
	work := t.TempDir()
	for i := 0; i < 2; i++ {
		path := filepath.Join(work, "home", "logs", fmt.Sprint(i))
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := runFolder(work); err == nil {
		t.Fatal("Accepted ambiguous result folder")
	}
}

func TestLinkedOutput(t *testing.T) {
	work, other := t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(work, "home", "logs"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, filepath.Join(work, "home", "logs", "id")); err != nil {
		t.Skip(err)
	}
	if _, err := runFolder(work); err == nil {
		t.Fatal("Followed linked output folder")
	}
	file := filepath.Join(other, "data.json")
	if err := os.WriteFile(file, []byte(after), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(work, "end.json")
	if err := os.Symlink(file, link); err != nil {
		t.Skip(err)
	}
	if _, err := Dantooine.readDump(link); err == nil {
		t.Fatal("Followed linked dump")
	}
}
func TestScaleReport(t *testing.T) {
	for _, mode := range []string{"fsr-ready", "fsr-fallback", "fsr-errors", "fsr-starting", "fsr-inactive", "fsr-legacy"} {
		t.Run(mode, func(t *testing.T) {
			c := fixture(t, mode)
			c.Settings["display.msaa"] = "fsr_quality"
			r, err := Run(context.Background(), c, nil)
			if err != nil {
				t.Fatal(err)
			}
			ready := mode == "fsr-ready"
			if !r.FSRRequested || r.FSRReady != ready || strings.Contains(r.String(), "не подтвердил") == ready {
				t.Fatal(r.String())
			}
			if strings.Contains(r.String(), "117,5 МиБ") != (mode != "fsr-legacy") {
				t.Fatal(r.String())
			}
		})
	}
}
