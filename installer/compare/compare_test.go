package compare

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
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

var portraitNames = []string{"n_traskh.mdl", "n_traskh.mdx", "n_traskh.tga", "n_traskh_slp.tga", "n_repsold01.tga", "n_repsold01_n.tpc", "n_repsold01_rm.tga", "n_repsold01_h.tpc", "n_repsold01_e.tpc"}

func fake(mode string) int {
	work, err := os.Getwd()
	if err != nil {
		return 1
	}
	after := filepath.Base(work) == "after"
	calibration := filepath.Base(work) == "calibration"
	if strings.HasPrefix(filepath.Base(work), ".landscape-") {
		return fakeLandscape(mode, work)
	}
	if !after && !calibration && filepath.Base(work) != "before" {
		return 2
	}
	script := "wait world; tick 375; anim 3; camera 4.014222 2.271760 2.630000 195.000000 -4 36; wait 1500ms; wait 60f; dump start; screenshot portrait; dump end; quit"
	if calibration {
		script = "wait world; tick 375; anim 3; wait 1500ms; wait 60f; dump start; quit"
	}
	carthHair := strings.HasPrefix(mode, "carthHair")
	carth := strings.HasPrefix(mode, "carth") && !carthHair
	player := carthHair || strings.HasPrefix(mode, "pfhc01") || strings.HasPrefix(mode, "pmhb05") || strings.HasPrefix(mode, "pfha01")
	body, head, names := "n_repsold", "n_traskh", portraitNames
	if carth {
		body, head, names = "p_carthbb", "p_carthh", []string{"p_carthh.mdl", "p_carthh.mdx", "p_carthh01.tga"}
	} else if carthHair {
		body, head, names = "p_carthbb", "p_carthh", []string{"p_carthh01_slp.tga", "p_carthh01_n.tga"}
	} else if player {
		body, head = "pfbal", "pfhc01"
		if strings.HasPrefix(mode, "pmhb05") {
			body, head = "pmbbl", "pmhb05"
		} else if strings.HasPrefix(mode, "pfha01") {
			head = "pfha01"
		}
		names = []string{head + "_slp.tga", head + "_n.tga"}
	}
	want := []string{"--profile", filepath.Join(work, "profile.toml"), "--lighting", "enhanced", "play", "--stage", "end_m01aa", "--body", body, "--head", head, "--walk", "--moves", "12s yaw 0", "--headless", "--size", "1280x720", "--cmds", script}
	if !slices.Equal(os.Args[1:], want) {
		return 3
	}
	base := os.Getenv("SPIRE_FAKE_DIR")
	geometry, detail := "off", "off"
	if after && strings.HasPrefix(mode, "people") {
		detail = "people"
	} else if after && !carth && !player && mode != "pack" && !strings.HasPrefix(mode, "materials") {
		geometry = "on"
	}
	materials := "off"
	if player || after && (strings.HasPrefix(mode, "materials") || mode == "all" || mode == "peopleMixed") {
		materials = "on"
	}
	for key, val := range map[string]string{
		"HOME": filepath.Join(work, "home"), "STORE": filepath.Join(work, "store"), "SAVES": filepath.Join(work, "saves"),
		"SETTINGS": filepath.Join(work, "settings.json"), "NO_JA": "1", "JA": "", "MUTE": "1", "MOVIES": "0", "NO_SPLASH": "1",
		"KOTOR1": filepath.Join(base, "KOTOR I"), "KOTOR2": filepath.Join(base, "KOTOR II"), "SIDE_CAM": "",
		"SPIRE_MODELS": geometry, "SPIRE_DETAIL": detail, "SPIRE_PORTRAITS": materials, "PERF": "", "SIDE_CAM_FOE": "", "ANIM_HOLD": "",
	} {
		if !strings.EqualFold(os.Getenv("KJK_"+key), val) {
			return 4
		}
	}
	if mode == "materials" || mode == "geometry" || carth || player {
		shaders := os.Getenv("KJK_SHADER_DIR")
		if player || after && mode == "materials" {
			source, err := os.ReadFile(filepath.Join(shaders, "odyssey_ambient.wesl"))
			if err != nil || !bytes.Contains(source, []byte("let portrait =")) {
				return 41
			}
		} else if shaders != "" {
			return 42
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
	if after && (player || carth || mode == "pack" || mode == "both" || mode == "all" || mode == "peopleMixed") {
		contents += layer
		list, err := os.ReadDir(filepath.Join("assets", "Override"))
		if err != nil || len(list) != len(names) {
			return 7
		}
		for _, e := range list {
			if !slices.Contains(names, e.Name()) {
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
	var log string
	if (geometry == "on" && mode != "none") || (after && mode == "peopleLegacy") {
		log += "Spire Light N_RepSold/N_TraskH added vertices: face=35 hair=0 cloth=0\n"
	}
	if (after && (mode == "people" || mode == "peopleLegacy" || mode == "unexpectedDetail")) ||
		(!after && !calibration && mode == "peopleBefore") {
		log += "INFO kjk_game::viewer: Spire Light detail N_TraskH kind=Head added=45\r\n"
		fmt.Fprintln(os.Stderr, "Spire Light detail n_repsold kind=Body added=202")
	}
	if after && (mode == "peopleMissing" || mode == "peopleMixed") {
		log += "Spire Light detail p_carthh kind=Head added=71\nSpire Light detail n_repsold kind=Body added=0\n"
	}
	if materials == "on" && mode != "materialsMissing" || mode == "materialsEarly" {
		log += "Spire Light portrait n_traskh/mesh-f material=skin\nSpire Light portrait n_traskh/mesh-f material=skin\nSpire Light portrait N_TraskH/mesh-eyes material=eyes\n"
		if mode == "all" {
			log += "Spire Light portrait n_traskh/untrusted_mesh material=mask\n"
		}
		fmt.Fprintln(os.Stderr, "Spire Light portrait n_traskh/mesh-h material=hair\nSpire Light portrait n_repsold/untrusted_mesh material=cloth")
	}
	if player {
		surface, eye, material := head, head, "skin"
		if after {
			material = "mask"
			if strings.HasSuffix(mode, "OtherMask") {
				surface = "pfhc01"
			}
		}
		if !after && !calibration && strings.HasSuffix(mode, "OtherEyes") {
			eye = "pmhb05"
		}
		log += fmt.Sprintf("Spire Light portrait %s/head material=%s\n", surface, material)
		fmt.Fprintf(os.Stderr, "Spire Light portrait %s/eyera material=eyes\n", eye)
	}
	if log != "" {
		if err := os.WriteFile(filepath.Join(dir, "kjk.log"), []byte(log), 0600); err != nil {
			return 13
		}
	}
	state := `{"frame":24,"facts":{"sim":{"module":"END_M01AA","tick":375,"hash":"01234aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
	"play":{"soles_m":[3,2,1],"view":[0,0,0]},
	"scene":{"name":"play n_repsold in end_m01aa"},
	"rtwp":{"mode":"kjk.kotor.classic_rtwp","me":{"rig":"OdysseyNative"}},
	"characters":{"roster":[{"id":0,"who":"player 0","alive":true,"legs":"BOTH_STAND1","torso":"BOTH_STAND1","head_pitch":0,"head_yaw":0,"legs_yaw":90}]},
	"pipelines":{"total":25,"failed":0,"waiting":0},"lighting":{"active":32}}}`
	if (carth || player) && !(after && strings.HasSuffix(mode, "WrongBody")) {
		state = strings.Replace(state, "play n_repsold", "play "+body, 1)
	}
	if after {
		for _, invalid := range []struct{ mode, from, to string }{
			{"turn", `"head_yaw":0`, `"head_yaw":1`},
			{"noPitch", `"head_pitch":0`, `"head_pitch":null`},
			{"cold", `"waiting":0`, `"waiting":2`},
			{"missingShader", `"failed":0`, `"failed":null`},
			{"light", `"active":32`, `"active":31`},
			{"dead", `"alive":true`, `"alive":false`},
			{"brokenHash", "01234", "xyzab"},
			{"wrongPose", "BOTH_STAND1", "BOTH_RUN1"},
			{"otherRig", "OdysseyNative", "JaHybrid"},
			{"noXYZ", "3,2,1", "3,null,1"},
		} {
			if mode == invalid.mode {
				state = strings.Replace(state, invalid.from, invalid.to, 1)
			}
		}
	}
	if mode == "desync" && after {
		state = strings.Replace(state, "01234", "51849", 1)
	}
	for _, name := range []string{"start.json", "end.json"} {
		if name == "end.json" && mode != "sameFrame" {
			state = strings.Replace(state, `"frame":24`, `"frame":25`, 1)
		}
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
	cfg.People = strings.HasPrefix(mode, "people")
	cfg.Portraits = strings.HasPrefix(mode, "materials") || mode == "all" || mode == "peopleMixed"
	if strings.HasPrefix(mode, "materials") || (cfg.People && mode != "peopleLegacy" && mode != "peopleMixed") {
		cfg.Geometry = false
	}
	for _, name := range []string{"dialog.tlk", "chitin.key", "modules/end_m01aa.rim"} {
		file(t, filepath.Join(cfg.K1, name), []byte("game"))
	}
	file(t, filepath.Join(cfg.K2, "dialog.tlk"), []byte("game"))
	file(t, filepath.Join(cfg.Root, "User", "settings.json"), []byte("kept"))
	t.Setenv("SPIRE_FAKE_PORTRAIT", mode)
	t.Setenv("SPIRE_FAKE_DIR", base)
	for _, key := range []string{"KJK_PERF", "KJK_SIDE_CAM_FOE", "KJK_ANIM_HOLD", "KJK_JA", "KJK_HOME", "KJK_SAVES", "KJK_KOTOR1", "KJK_STORE", "KJK_SPIRE_PORTRAITS", "KJK_SPIRE_MODELS", "KJK_SPIRE_DETAIL"} {
		t.Setenv(key, "old")
	}
	return cfg
}

func withPack(t *testing.T, c *Config, names ...string) {
	t.Helper()
	withPackSource(t, c, "test", names...)
}

func withPackSource(t *testing.T, c *Config, source string, names ...string) {
	t.Helper()
	c.Pack = filepath.Join(c.Root, "User", "Characters")
	var files []map[string]any
	for _, name := range names {
		data := []byte(name)
		file(t, filepath.Join(c.Pack, "Override", name), data)
		files = append(files, map[string]any{"name": name, "size": len(data), "source": source, "sha256": fmt.Sprintf("%x", sha256.Sum256(data))})
	}
	manifest, _ := json.Marshal(map[string]any{"schema": 1, "game": "k1", "files": files})
	file(t, filepath.Join(c.Pack, "spire-manifest.json"), manifest)
	file(t, filepath.Join(c.Pack, "mod.toml"), []byte("must not be copied"))
}

func TestFemaleUniform(t *testing.T) {
	c := fixture(t, "pack")
	c.Uniform = FemaleUniform
	want := []string{"n_repsold_f.mdl", "n_repsold_f.mdx", "n_repsold_f01.tpc"}
	withPackSource(t, &c, "jc", append(slices.Clone(want), "n_repsold.mdl", "n_repsold.mdx", "n_repsold01.tga")...)
	meta := filepath.Join(c.Pack, "spire-manifest.json")
	work := t.TempDir()
	ok, err := c.preparePack(context.Background(), work)
	if !ok || err != nil {
		t.Fatal(ok, err)
	}
	files, err := os.ReadDir(filepath.Join(work, "assets", "Override"))
	if err != nil || len(files) != len(want) {
		t.Fatal(files, err)
	}
	for _, f := range files {
		if !slices.Contains(want, f.Name()) {
			t.Fatal(f.Name())
		}
	}
	if body, head := c.portraitModels(); head != "pfha01" || body != "n_repsold_f" || MaleUniform.body() != "n_repsold" || MaleUniform.head() != "n_traskh" {
		t.Fatal("unexpected soldier model")
	}
	for _, u := range []Uniform{MaleUniform, FemaleUniform} {
		cmd := portraitScript(state{soles: [3]float64{3, 2, 1}}, u)
		if !strings.Contains(cmd, "camera 6.622222 2.970571 2.130000 195.000000 -4 36;") {
			t.Fatal(cmd)
		}
	}
	page := string(c.page(shot{}, shot{}, true))
	if !strings.Contains(page, "женская форма") || strings.Contains(page, "Героиня PFHA01") || strings.Contains(page, "Траск") || strings.Contains(page, "{{") {
		t.Fatal("wrong report")
	}
	// A model without its texture cannot stand in for the female kit.
	raw, err := os.ReadFile(meta)
	if err != nil {
		t.Fatal(err)
	}
	file(t, meta, bytes.ReplaceAll(raw, []byte("n_repsold_f01.tpc"), []byte("other.tpc")))
	if ok, err := c.preparePack(context.Background(), t.TempDir()); ok || err == nil {
		t.Fatal("missing texture accepted")
	}
	c.Uniform = Uniform(255)
	if _, err := Run(context.Background(), c, nil); err == nil {
		t.Fatal("unknown selection accepted")
	}
}

func TestUniformOnly(t *testing.T) {
	for _, tc := range []struct {
		name, source string
		extra        string
		want         bool
	}{
		{"male", "jc", "n_repsold_f01.tpc", true},
		{"other author", "test", "", false},
		{"head", "jc", "n_traskh.tga", false},
		{"no model", "jc", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := fixture(t, "pack")
			c.Uniform = MaleUniform
			names := []string{"n_repsold.mdl", "n_repsold.mdx"}
			if tc.extra != "" {
				names = append(names, tc.extra)
			}
			if tc.name == "no model" {
				names = []string{"n_repsold01.tga"}
			}
			withPackSource(t, &c, tc.source, names...)
			work := t.TempDir()
			ok, err := c.preparePack(context.Background(), work)
			if ok != tc.want || (err == nil) != tc.want {
				t.Fatal(ok, err)
			}
			if !ok {
				return
			}
			items, err := os.ReadDir(filepath.Join(work, "assets", "Override"))
			if err != nil || len(items) != 2 || items[0].Name() != "n_repsold.mdl" || items[1].Name() != "n_repsold.mdx" {
				t.Fatal(items, err)
			}
			if !bytes.Contains(c.page(shot{}, shot{}, true), []byte("JCarter426")) {
				t.Fatal("missing uniform attribution")
			}
			c.People = true
			if _, err := Run(context.Background(), c, nil); err == nil || !strings.Contains(err.Error(), "отдельно") {
				t.Fatal(err)
			}
		})
	}
}

func TestMetalLabelIsSharedByBothFrames(t *testing.T) {
	var cfg Config
	for _, on := range []bool{false, true} {
		cfg.Shaders.Metal = on
		page := cfg.page(shot{}, shot{}, false)
		if bytes.Contains(page, []byte("Для обоих кадров выбрана подсветка металла в тени.")) != on {
			t.Fatal("wrong metal lighting report")
		}
	}
}

func TestHairLightAfterOnly(t *testing.T) {
	var hair, mask shot
	hair.materials.observe([]byte("Spire Light portrait N_TraskH/strands material=hair"))
	mask.materials.observe([]byte("Spire Light portrait n_traskh/face material=mask\nSpire Light portrait n_repsold/other material=hair"))
	label := []byte("Для кадра «После» выбрана подсветка прядей.")
	for _, tc := range []struct {
		portraits, hair, face, masked, want bool
	}{
		{true, true, false, false, true},
		{true, true, true, true, true},
		{true, false, true, true, false},
		{false, true, true, true, false},
	} {
		cfg := Config{Portraits: tc.portraits}
		cfg.Shaders.Hair, cfg.Shaders.Face, cfg.Shaders.Masked = tc.hair, tc.face, tc.masked
		if cfg.sceneShaders(false).Hair || cfg.sceneShaders(true).Hair != tc.want {
			t.Fatalf("wrong hair lighting for %+v", tc)
		}
		if bytes.Contains(cfg.page(shot{}, hair, false), label) != tc.want ||
			bytes.Contains(cfg.page(hair, mask, false), label) {
			t.Fatalf("wrong hair lighting report for %+v", tc)
		}
	}
}

func TestTransparencyMatchesInBothFrames(t *testing.T) {
	t.Setenv("KJK_LEGACY_BLEND_MERGE", "stale")
	for merge, flag := range map[bool]string{true: "1", false: "0"} {
		cfg := Config{MergeTransparency: merge, GuardTransparency: true}
		cfg.Edges.SSR = true
		cfg.Motion.Feet = "collision"
		cfg.Motion.FreezeSway = true
		for _, after := range []bool{false, true} {
			var seen []string
			env := cfg.environment("work", after)
			guard := "on"
			if merge {
				guard = "off"
			}
			if !slices.Contains(env, "KJK_SPIRE_LAYER_GUARD="+guard) {
				t.Fatal("guard settings differed between frames")
			}
			if !slices.Contains(env, "KJK_FOOT_PLANT=collision") || !slices.Contains(env, "KJK_DANGLY=off") {
				t.Fatal("motion settings differed between frames")
			}
			if !slices.Contains(env, "KJK_SPIRE_SSR_EDGES=on") || !slices.Contains(env, "KJK_SPIRE_CONTACT_EDGES=off") {
				t.Fatal("filters differed between frames")
			}
			for _, pair := range env {
				k, v, _ := strings.Cut(pair, "=")
				if strings.EqualFold(k, "KJK_LEGACY_BLEND_MERGE") {
					seen = append(seen, v)
				}
			}
			if !slices.Equal(seen, []string{flag}) {
				t.Fatal(merge, after, seen)
			}
		}
	}
}

func TestRun(t *testing.T) {
	for _, mode := range []string{"geometry", "pack", "both", "materials", "all", "people", "peopleMixed"} {
		t.Run(mode, func(t *testing.T) {
			c := fixture(t, mode)
			c.Shaders.Face = mode == "materials" || mode == "geometry"
			if mode != "geometry" && mode != "materials" && mode != "people" {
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
			if err != nil || bytes.Count(page, []byte("data:image/png;base64,")) != 2 || bytes.Contains(page, []byte("{{")) || bytes.Contains(page, []byte("http://")) || bytes.Contains(page, []byte("https://")) || bytes.Contains(page, []byte(c.Root)) || !bytes.Contains(page, []byte("slider.oninput")) || !bytes.Contains(page, []byte("1 из 253 440")) {
				t.Fatal("broken comparison", err)
			}
			// The fake engine changes exactly one pixel at (640, 355).
			const index = (355-96)*480 + (640 - 400)
			mask := make([]byte, 480*528/8)
			mask[index/8] = 1 << (index % 8)
			if !bytes.Contains(page, []byte(`data-region="400 96 480 528"`)) ||
				!bytes.Contains(page, []byte(`data-mask="`+base64.StdEncoding.EncodeToString(mask)+`"`)) {
				t.Fatal("incorrect overlay position or pixel mask")
			}
			if bytes.Contains(page, []byte("Для кадра «После» выбрана подсветка лиц.")) != (mode == "materials") {
				t.Fatal("incorrect portrait light label")
			}
			if bytes.Contains(page, []byte("untrusted_mesh")) || bytes.Contains(page, []byte("RGB-маска")) != (mode == "all") ||
				bytes.Contains(page, []byte("Голова Траска (N_TraskH) — кожа, глаза, волосы")) != c.Portraits ||
				bytes.Contains(page, []byte("Форма Республики (N_RepSold) — ткань")) != c.Portraits {
				t.Fatal("material report missing, duplicated or unsafe")
			}
			if bytes.Contains(page, []byte("Персонажи и одежда")) != (mode == "people") ||
				bytes.Contains(page, []byte("KJK подтвердил детализацию головы Траска (N_TraskH) и формы Республики (N_RepSold).")) != (mode == "people") ||
				bytes.Contains(page, []byte("нет подтверждения детализации")) != (mode == "peopleMixed") ||
				c.People && bytes.Contains(page, []byte("Сглаживание")) {
				t.Fatal("incorrect detail report")
			}
			if data, err := os.ReadFile(filepath.Join(c.Root, "User", "settings.json")); err != nil || string(data) != "kept" || c.Settings["display.pbr"] != "false" {
				t.Fatal("session changed")
			}
		})
	}
}

func TestRefusals(t *testing.T) {
	for _, mode := range []string{"turn", "noPitch", "cold", "missingShader", "light", "dead", "brokenHash", "wrongPose", "otherRig", "noXYZ", "sameFrame",
		"same", "none", "desync", "move", "truncated", "skip", "hang", "missing", "hash", "nohead", "orphan", "modified", "materialsMissing", "materialsEarly", "maskOrphan", "maskConflict",
		"peopleMissing", "peopleBefore", "unexpectedDetail", "peopleLegacy"} {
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
			case "maskOrphan":
				withPack(t, &c, "n_traskh_slp.tga")
			case "maskConflict":
				withPack(t, &c, "n_traskh.tga", "n_traskh_slp.tga", "n_traskh_rm.tpc")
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
			case "materialsEarly", "materialsMissing":
				if !strings.Contains(err.Error(), "материал") {
					t.Fatal(err)
				}
			case "peopleBefore", "unexpectedDetail":
				if !strings.Contains(err.Error(), "детализации при выключенном режиме") {
					t.Fatal(err)
				}
			case "peopleMissing":
				if !strings.Contains(err.Error(), "не подтвердил детализацию") {
					t.Fatal(err)
				}
			case "peopleLegacy":
				if !strings.Contains(err.Error(), "сглаживание") {
					t.Fatal(err)
				}
			case "maskConflict":
				if !strings.Contains(err.Error(), "_rm") {
					t.Fatal(err)
				}
			case "orphan", "maskOrphan":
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

func TestPortraitDifferenceThreshold(t *testing.T) {
	a := []byte{0, 0, 0, 255, 1, 1, 1, 255, 90, 90, 90, 255, 20, 20, 20, 255}
	b := []byte{8, 8, 8, 255, 1, 1, 10, 255, 60, 30, 55, 255, 20, 20, 20, 0}
	for _, pair := range [][2][]byte{{a, b}, {b, a}} {
		count, mask := changedPixels(pair[0], pair[1])
		if count != 2 || !bytes.Equal(mask, []byte{0b0110}) {
			t.Fatal("expected RGB differences strictly over 8, counted once each", count, mask)
		}
	}
	if count, mask := changedPixels(a, a); count != 0 || len(mask) != 0 {
		t.Fatal("identical pixels produced an overlay")
	}
	if count, mask := changedPixels(a[:4], b[:4]); count != 0 || len(mask) != 0 {
		t.Fatal("difference at the threshold should leave the overlay disabled")
	}
}

func TestPortraitMaskEdges(t *testing.T) {
	const pixels = 480 * 528
	a, b := make([]byte, pixels*4), make([]byte, pixels*4)
	for _, p := range []int{0, 7, 8, 479, 480, pixels - 480, pixels - 1} {
		b[4*p+1] = 9
	}
	count, mask := changedPixels(a, b)
	expected := make([]byte, pixels/8)
	expected[0], expected[1] = 0x81, 1
	expected[59], expected[60] = 0x80, 1
	expected[len(expected)-60], expected[len(expected)-1] = 1, 0x80
	if count != 7 || !bytes.Equal(mask, expected) {
		t.Fatal("incorrect bit or row order", count, len(mask))
	}
}

func TestPortraitFile(t *testing.T) {
	for _, valid := range append(slices.Clone(portraitNames), "N_RepSold.MDL", "n_traskh_h.tpc", "n_traskh_rm.tga", "n_repsold01_e.txi") {
		if !IsPortraitAsset(valid) {
			t.Error(valid)
		}
	}
	for _, invalid := range []string{"n_traskh.exe", "n_traskh.ncs", "n_repsold_f.mdl", "n_repsoldh.tpc", "n_repsold02.tga", "Override/n_repsold.mdl", "../n_traskh.mdx", "n_repsold01_slp.tga", "n_traskh_slp.tpc", "n_traskh_slp.txi", "n_traskh01_slp.tga"} {
		if IsPortraitAsset(invalid) {
			t.Error(invalid)
		}
	}
}

func TestIgnoreUnrelatedMaterials(t *testing.T) {
	var m materials
	m.observe([]byte("Spire Light portrait p_carthh/mesh material=skin\nSpire Light portrait n_repsold/mesh material=eyes\nSpire Light portrait n_traskh/mesh material=cloth\nSpire Light portrait n_traskh/mesh material=skin2\nSpire Light portrait n_repsold_f/mesh material=cloth"))
	if m != (materials{}) || !strings.Contains(m.report(), "нет подтверждения") {
		t.Fatal(m)
	}
}

func TestDetailEvidence(t *testing.T) {
	var d detail
	for _, line := range []string{
		"n_traskh kind=Body added=1", "n_repsold kind=Head added=2",
		"n_traskh kind=Weapon added=3", "n_repsold kind=Droid added=4",
		"n_repsold_f kind=Body added=5", "p_carthh kind=Head added=6",
		"n_traskh kind=Head added=0", "n_repsold kind=Body added=000",
		"n_traskh kind=Head added=-1", "n_traskh kind=Head added=1.5",
		"n_traskh kind=Head added=2x", "n_traskh kind=Head added=2<script>",
	} {
		d.observe([]byte("Spire Light detail " + line + "\n"))
		if d != (detail{}) {
			t.Fatalf("accepted unrelated detail record %q", line)
		}
	}
	for _, tc := range []struct {
		line string
		want detail
	}{
		{"N_TraskH kind=Head added=15", detail{head: true}},
		{"N_RepSold kind=Body added=1", detail{body: true}},
	} {
		var got detail
		for range 2 {
			got.observe([]byte("INFO kjk_game::viewer: Spire Light detail " + tc.line + "\r\n"))
		}
		if got != tc.want || strings.Contains(got.report(), "N_TraskH") != tc.want.head ||
			strings.Contains(got.report(), "N_RepSold") != tc.want.body {
			t.Fatal(tc.line, got.report())
		}
	}
}
