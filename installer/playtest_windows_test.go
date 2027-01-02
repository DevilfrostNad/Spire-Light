package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"spirelight/discover"
	"spirelight/mods"
)

// Local opt-in only. Both captures run under a temporary installation with
// a fresh profile. Never log the player's dialogue, paths or game output.
func TestPackagedK1(t *testing.T) {
	if os.Getenv("SPIRE_GAME_TEST") != "1" {
		t.Skip("requires the verified combined payload and local KOTOR installs")
	}
	bundle, err := bundled()
	testOK(t, err)
	exe, err := os.Executable()
	testOK(t, err)
	expected := os.Getenv("SPIRE_TEST_PLAYER_SHA256")
	if !regexp.MustCompile("^[0-9a-f]{64}$").MatchString(expected) {
		t.Fatal("provide the verified kjk.exe digest in SPIRE_TEST_PLAYER_SHA256")
	}
	o := options{K1: os.Getenv("SPIRE_TEST_K1"), K2: os.Getenv("SPIRE_TEST_K2"), Preset: "balanced", Geometry: true}
	ja := os.Getenv("SPIRE_TEST_JA")
	alt := os.Getenv("SPIRE_TEST_ALT_K1")
	if alt != "" && !filepath.IsAbs(alt) {
		t.Fatal("use an absolute SPIRE_TEST_ALT_K1 path")
	}
	if !filepath.IsAbs(o.K1) || !filepath.IsAbs(o.K2) || (ja != "" && !filepath.IsAbs(ja)) {
		t.Fatal("use absolute paths in SPIRE_TEST_K1, SPIRE_TEST_K2 and optional SPIRE_TEST_JA")
	}
	useOverride := os.Getenv("SPIRE_TEST_ALT_OVERRIDE") == "1"
	if useOverride && alt == "" {
		t.Fatal("SPIRE_TEST_ALT_OVERRIDE requires an explicit alternate K1")
	}
	var expectedLine []byte
	if idx := os.Getenv("SPIRE_TEST_TRASK_ROW"); idx != "" {
		n, err := strconv.ParseUint(idx, 10, 32)
		if alt == "" || err != nil {
			t.Fatal("SPIRE_TEST_TRASK_ROW requires an alternate game and a numeric row")
		}
		original, err := discover.K1DataRoot(o.K1, o.K2)
		testOK(t, err)
		other, err := discover.K1DataRoot(alt, o.K2)
		testOK(t, err)
		expectedLine, err = traskProbe(filepath.Join(original, "dialog.tlk"), filepath.Join(other, "dialog.tlk"), uint32(n))
		testOK(t, err)
	}
	packs := os.Getenv("SPIRE_TEST_LOCAL_PACKS") == "1"
	guard := os.Getenv("SPIRE_TEST_LAYER_GUARD") == "1"
	face := os.Getenv("SPIRE_TEST_FACE_FILL") == "1"
	aa := "taa"
	if os.Getenv("SPIRE_TEST_FSR_QUALITY") == "1" {
		aa = "fsr_quality"
	}
	for _, mode := range []string{"classic", "ja"} {
		t.Run(mode, func(t *testing.T) {
			if mode == "ja" && ja == "" {
				t.Skip("no Jedi Academy path supplied")
			}
			base := t.TempDir()
			t.Setenv("LOCALAPPDATA", base)
			root := filepath.Join(base, "SpireLight")
			setup := installer{root: root, self: exe, data: bundle, inspect: func(path string, i installation) error {
				sum, err := fileDigest(filepath.Join(path, playerPath))
				if err != nil || sum != expected {
					return fmt.Errorf("unexpected staged executable")
				}
				manifest, err := existing(path, "App/Engine/SPIRE-ENGINE.json")
				if err != nil || !combinedPlayer(playerSchema(manifest, sum, false)) {
					return fmt.Errorf("unexpected staged engine")
				}
				return validateProfile(path, i)
			}, report: func(int, string) {}}
			note, err := setup.install(o)
			testOK(t, err)
			if note != "" {
				t.Fatal("unexpected install notice")
			}
			record, err := readRecord(root)
			testOK(t, err)
			s, err := loadSession(root, record)
			testOK(t, err)
			if record.PlayerSHA != expected || !s.edgeSupport || !s.lensSupport || !s.speechSupport || s.p.MergeTransparency || s.p.GuardTransparency || (guard && !s.guardSupport) {
				t.Fatal("incorrect engine capabilities or transparency default")
			}
			var signature string
			if alt != "" {
				// Exercise the translation selector without requiring a specific
				// language. A control run can use the original English game.
				info, err := localization(alt, o.K2)
				testOK(t, err)
				if useOverride && !info.Overrides {
					t.Fatal("missing alternate Override files")
				}
				s.p.RussianK1, s.p.Russian, s.p.UseOverride = alt, true, useOverride
				signature, err = languageSignature(s)
				testOK(t, err)
				t.Logf("alternate K1, samples=%d Cyrillic=%t UTF8=%t voice files=%t", info.Samples, info.Cyrillic, info.UTF8, info.Voice)
			}
			s.p.GuardTransparency = guard
			s.p.AutoCheck = false
			s.p.Motion.Speech = true
			s.p.Detail = modelDetail{People: true, Armor: true, Weapons: true, Droids: true}
			s.setPortraits(true)
			if face {
				s.p.FaceFill = true
				s.settings[roomFill.key] = "0.35"
			}
			for k, v := range map[string]string{
				"game.combat_mode": classic, "game.autosave": "false", "feedback.tutorials": "false",
				"display.msaa": aa, "display.size": "1280x720", "display.mode": "window",
				"display.frame_limit": "60", "display.vsync": "false", "display.preset": "custom",
			} {
				s.settings[k] = v
			}
			if mode == "ja" {
				s.selectAcademy(ja, true)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
			defer cancel()
			if packs {
				_, err := mods.AddContainerSounds(root)
				testOK(t, err)
				_, err = mods.AddPassageLight(root)
				testOK(t, err)
				report, err := s.overlapReport(ctx)
				testOK(t, err)
				for _, field := range []string{"дополнений — 4.", "в Override — 0.", "records — 2. Общих — 0.", "по ячейкам — 0."} {
					if !strings.Contains(report, field) || strings.Contains(report, "неполная") {
						t.Fatal("unexpected overlap or incomplete profile check")
					}
				}
			}
			testOK(t, s.prepare(ctx))
			if packs {
				profile, err := os.ReadFile(filepath.Join(root, runPath))
				testOK(t, err)
				one, two := bytes.Index(profile, []byte("../Addons/"+mods.ContainerID)), bytes.Index(profile, []byte("../Addons/"+mods.PassageID))
				if one < 0 || two <= one {
					t.Fatal("missing or reordered local packs")
				}
			}
			s, err = loadSession(root, record)
			testOK(t, err)
			if s.settings["display.msaa"] != aa || !s.p.Motion.Speech || !s.p.Portraits || !s.p.Ship || !s.p.Haze || s.layerGuard() != guard || s.faceFill() != face {
				t.Fatal("lost profile options")
			}
			// Force the same line in both combat modes and compare the frozen state.
			const script = "wait world; tick 4550; wait 4s; wait 60f; dump speech; ui keys tap F2; wait 4s; ui keys tap KeyF; wait 5s; dump focus; screenshot portrait; ui keys tap F2; wait 2500ms; dump back; tick run; wait 600ms; dump resumed; quit"
			cmd := s.command(ctx, "--profile", filepath.Join(root, runPath), "play", "--stage", "end_m01aa",
				"--made", "soldier:po_pmhb5:SpireTest", "--moves", "35s yaw 0; 100ms reply 1; 22s yaw 0",
				"--headless", "--size", "1280x720", "--cmds", script)
			if alt != "" && (!s.p.Russian || s.p.UseOverride != useOverride || s.p.K1R || s.effective().K1 != alt ||
				s.settings["install.k1"] != alt || !slices.Contains(cmd.Env, "KJK_KOTOR1="+alt)) {
				t.Fatal("alternate K1 selection lost after profile reload")
			}
			detail := "KJK_SPIRE_DETAIL=people,armor,weapons,droids"
			if s.stockGearSupport {
				detail += ",stock-only"
			}
			for _, v := range []string{"KJK_LEGACY_BLEND_MERGE=0", "KJK_SPIRE_SPEECH=on", "KJK_SPIRE_PORTRAITS=on", detail} {
				if !slices.Contains(cmd.Env, v) {
					t.Fatalf("expected %s", v)
				}
			}
			if !slices.Contains(cmd.Env, "KJK_SPIRE_LAYER_GUARD="+map[bool]string{true: "on", false: "off"}[guard]) {
				t.Fatal("incorrect guard option")
			}
			// Exercise the exact shader selection used by the launcher.
			testOK(t, s.shaders().Attach(cmd, filepath.Join(root, "User"), reparse))
			var shaderDir string
			for _, entry := range cmd.Environ() {
				if path, ok := strings.CutPrefix(entry, "KJK_SHADER_DIR="); ok {
					shaderDir = path
				}
			}
			if (shaderDir != "") != (guard || face) {
				t.Fatal("shader selection disagrees with profile")
			}
			if face {
				source, err := os.ReadFile(filepath.Join(shaderDir, "odyssey_ambient.wesl"))
				testOK(t, err)
				if !bytes.Contains(source, []byte("let portrait =")) {
					t.Fatal("missing face lighting shader")
				}
			}
			if guard {
				info, err := os.Lstat(filepath.Join(shaderDir, "legacy_blend.wesl"))
				testOK(t, err)
				if !info.Mode().IsRegular() || reparse(info) || info.Size() == 0 {
					t.Fatal("missing verified layer shader")
				}
			}
			// The default player log only includes warnings. Require positive
			// evidence of INFO output even when checking that the guard is off.
			cmd.Env = append(cmd.Env, "RUST_LOG=info", "KJK_STORE="+filepath.Join(base, "store"), "KJK_MOVIES=0", "KJK_MUTE=1", "KJK_NO_SPLASH=1", "KJK_UNCAPPED=1")
			err = cmd.Run()
			s.afterPlayer()
			testOK(t, err)
			logs, err := filepath.Glob(filepath.Join(root, "User", "logs", "*", "speech.json"))
			testOK(t, err)
			if len(logs) != 1 {
				t.Fatal("missing or ambiguous dialogue capture")
			}
			checkPackagedConversation(t, filepath.Dir(logs[0]), mode, aa, expectedLine)
			log, err := os.ReadFile(filepath.Join(filepath.Dir(logs[0]), "kjk.log"))
			testOK(t, err)
			if packs && !bytes.Contains(log, []byte("The profile has 4 mods.")) {
				t.Fatal("engine did not report both local packs")
			}
			if !bytes.Contains(log, []byte("INFO kjk_game::viewer: Spire Light detail ")) {
				t.Fatal("no INFO evidence of the requested model detail")
			}
			if bytes.Contains(log, []byte("INFO game_render::legacy_blend: Spire Light layer guard active")) != guard {
				t.Fatal("guard activation disagrees with profile")
			}
			if face && (!bytes.Contains(log, []byte("Spire Light portrait n_traskh/head material=skin")) ||
				!bytes.Contains(log, []byte("Spire Light portrait n_traskh/eye"))) {
				t.Fatal("missing Trask portrait evidence")
			}
			if (guard || face) && !bytes.Contains(log, []byte("INFO kjk_game::shader_checks: KJK_SHADER_DIR: the shaders it holds are read from "+shaderDir)) {
				t.Fatal("missing evidence of the selected shader directory")
			}
			if alt != "" {
				after, err := languageSignature(s)
				testOK(t, err)
				if after != signature {
					t.Fatal("dialog.tlk changed during the run")
				}
			}
			testOK(t, s.ready())
		})
	}
}

// A session's saber rules persist across F7. Check the active mode and
// movement separately. A missing JSON field must not count as JA's null.
func expectedPlayMode(mode string, active json.RawMessage, rig, locomotion string) bool {
	switch mode {
	case "classic":
		return string(active) == `"kjk.kotor.classic_rtwp"` && rig == "OdysseyNative" && locomotion == "GroundNav"
	case "ja":
		return string(active) == "null" && rig == "JaHybrid" && locomotion == "JaDefault"
	}
	return false
}

func TestLiveModeEvidence(t *testing.T) {
	for _, sample := range []struct {
		mode, active, rig, locomotion string
	}{
		{"classic", `"kjk.kotor.classic_rtwp"`, "OdysseyNative", "GroundNav"},
		{"ja", "null", "JaHybrid", "JaDefault"},
	} {
		raw := json.RawMessage(sample.active)
		if !expectedPlayMode(sample.mode, raw, sample.rig, sample.locomotion) ||
			expectedPlayMode(sample.mode, nil, sample.rig, sample.locomotion) ||
			expectedPlayMode(sample.mode, raw, "other", sample.locomotion) ||
			expectedPlayMode(sample.mode, raw, sample.rig, "other") {
			t.Fatal("wrong combat evidence for", sample.mode)
		}
	}
}

func checkPackagedConversation(t *testing.T, dir, mode, aa string, expectedLine []byte) {
	t.Helper()
	var frozen string
	var envelope float64
	for _, stage := range []string{"speech", "focus", "back", "resumed"} {
		data, err := os.ReadFile(filepath.Join(dir, stage+".json"))
		testOK(t, err)
		var row struct {
			Facts struct {
				Sim struct {
					Module, Hash string
					Tick         int
					Faults       []json.RawMessage `json:"script_faults"`
				}
				Duel struct{ Rules string }
				RTWP struct {
					Mode json.RawMessage
					Me   struct{ Rig, Locomotion string }
				}
				Pipelines struct{ Total, Waiting, Failed int }
				FSR       struct {
					State        string
					Failures     *int
					HoldsContext bool `json:"holds_context"`
					Fallback     any
				}
				Photo struct {
					On     bool
					Focus  *float64 `json:"focus_m"`
					Native *bool    `json:"native_size"`
					Hints  []string
				}
				Dialogue struct {
					Dialog, Said string
					Entry        int
					Voiced       bool
					Mouth        struct{ Coarticulation, Bound, Posed bool }
					Voice        *struct{ Envelope *float64 } `json:"speech_sample"`
				}
			}
		}
		testOK(t, json.Unmarshal(data, &row))
		f := row.Facts
		if f.Sim.Module != "end_m01aa" || f.Duel.Rules != map[string]string{"classic": "advanced", "ja": "ja"}[mode] ||
			f.Pipelines.Total <= 0 || f.Pipelines.Failed != 0 || f.Pipelines.Waiting != 0 {
			t.Fatalf("%s: wrong scene, combat rules or shaders", stage)
		}
		if f.Sim.Faults == nil || len(f.Sim.Faults) > 0 ||
			!expectedPlayMode(mode, f.RTWP.Mode, f.RTWP.Me.Rig, f.RTWP.Me.Locomotion) {
			t.Fatalf("%s: script fault, missing report or wrong live combat mode", stage)
		}
		if aa == "fsr_quality" && (f.FSR.State != "ready" || !f.FSR.HoldsContext || f.FSR.Failures == nil || *f.FSR.Failures != 0 || f.FSR.Fallback != nil) {
			t.Fatalf("%s: FSR Quality not active", stage)
		}
		if stage == "focus" {
			if !f.Photo.On || f.Photo.Native == nil {
				t.Fatal("photo mode or render size missing")
			}
			if aa == "fsr_quality" {
				// With upscaling the shutter remains available, but manual
				// depth of field is intentionally limited to native rendering.
				if *f.Photo.Native || f.Photo.Focus != nil || len(f.Photo.Hints) != 2 ||
					!strings.Contains(f.Photo.Hints[0], "Focus unavailable with scaling or FSR.") ||
					!strings.Contains(f.Photo.Hints[1], "Enter or left click") {
					t.Fatal("scaled photo did not preserve the shutter and explain focus")
				}
			} else if !*f.Photo.Native || f.Photo.Focus == nil || math.Abs(*f.Photo.Focus-2) > 0.00001 {
				t.Fatal("native focus did not engage")
			}
		} else if f.Photo.On || f.Photo.Focus != nil {
			t.Fatalf("%s: camera did not reset", stage)
		}
		if stage == "resumed" {
			if f.Sim.Tick <= 4550 {
				t.Fatal("simulation did not resume")
			}
			continue
		}
		d := f.Dialogue
		if d.Dialog != "end_trask01" || d.Entry != 57 || !d.Voiced || !d.Mouth.Coarticulation || !d.Mouth.Bound || !d.Mouth.Posed ||
			d.Voice == nil || d.Voice.Envelope == nil || *d.Voice.Envelope <= 0 || *d.Voice.Envelope > 1 {
			t.Fatalf("%s: unexpected lip or voice state", stage)
		}
		if expectedLine != nil && !matchesTalkRow(d.Said, expectedLine) {
			t.Fatalf("%s: wrong alternate dialogue line", stage)
		}
		if stage == "speech" {
			frozen = f.Sim.Hash
			envelope = *d.Voice.Envelope
		}
		if len(frozen) != 64 || f.Sim.Tick != 4550 || f.Sim.Hash != frozen || *d.Voice.Envelope != envelope {
			t.Fatalf("%s: world or voice advanced during the shot", stage)
		}
	}
	shot, err := os.Open(filepath.Join(dir, "portrait.png"))
	testOK(t, err)
	defer shot.Close()
	frame, err := png.Decode(shot)
	testOK(t, err)
	if frame.Bounds().Dx() != 1280 || frame.Bounds().Dy() != 720 {
		t.Fatal("wrong render size")
	}
}
