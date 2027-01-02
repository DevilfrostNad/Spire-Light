package main

import (
	"context"
	"encoding/binary"
	"errors"

	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestRetryOnlyPlayerLocksBeforeWriting(t *testing.T) {
	checks := 0
	run := func() error {
		checks++
		if checks < 3 {
			return errPlayerBusy
		}
		return nil
	}
	testOK(t, retryPlayerBusy(context.Background(), run))
	if checks != 3 {
		t.Fatal(checks)
	}
	other := errors.New("write failed")
	checks = 0
	if retryPlayerBusy(context.Background(), func() error { checks++; return other }) != other || checks != 1 {
		t.Fatal("retried a write error")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	checks = 0
	if retryPlayerBusy(ctx, func() error { checks++; cancel(); return errPlayerBusy }) != context.Canceled || checks != 1 {
		t.Fatal("cancellation was ignored")
	}
	if retryPlayerBusy(ctx, run) != context.Canceled || checks != 1 {
		t.Fatal("called after cancellation")
	}
}

func TestSeamGuardIsOptInAndIsolated(t *testing.T) {
	setup, o := testInstaller(t)
	i := installTest(t, setup, o)
	s, err := loadSession(setup.root, i)
	testOK(t, err)
	t.Setenv("KJK_SHADER_DIR", t.TempDir())
	want := maps.Clone(s.settings)
	for _, flags := range []int{0, 1, 2, 3, 0} {
		on, room := flags&1 != 0, flags&2 != 0
		s.p.LightmapGuard = on
		s.p.RoomGuard = room
		s.p.RoomContrast = room && on
		testOK(t, s.store(""))
		reloaded, err := loadSession(setup.root, i)
		testOK(t, err)
		if reloaded.p.LightmapGuard != on || reloaded.p.RoomGuard != room ||
			reloaded.p.RoomContrast != s.p.RoomContrast || !maps.Equal(want, reloaded.settings) {
			t.Fatal("isolated shader preference not preserved")
		}
		cmd, err := reloaded.playerCommand()
		testOK(t, err)
		count := 0
		for _, kv := range cmd.Environ() {
			if path, ok := strings.CutPrefix(kv, "KJK_SHADER_DIR="); ok {
				count++
				if filepath.Dir(path) != filepath.Join(setup.root, "User") {
					t.Fatal("leaked external shader folder")
				}
			}
		}
		if (on || room) && count != 1 || !on && !room && count != 0 {
			t.Fatal(on, count)
		}
	}
}

func TestDeepWaterIsOptIn(t *testing.T) {
	setup, o := testInstaller(t)
	record := installTest(t, setup, o)
	s, err := loadSession(setup.root, record)
	testOK(t, err)
	if s.p.WaterGuard || s.shaders().Water {
		t.Fatal("enabled by default")
	}
	s.p.WaterGuard = true
	settings := maps.Clone(s.settings)
	testOK(t, s.store(""))
	s, err = loadSession(setup.root, record)
	testOK(t, err)
	t.Setenv("KJK_DEPTH_PREPASS", "none")
	if !s.p.WaterGuard || !maps.Equal(s.settings, settings) {
		t.Fatal("wrong settings after restart")
	}
	t.Setenv("KJK_SHADER_DIR", t.TempDir())
	for _, c := range []struct {
		enhanced, supported bool
		light, water, aa    string
		enabled             bool
	}{
		{true, true, "enhanced", "enhanced", "taa", true},
		{true, true, "baked", "", "fsr_quality", true},
		{true, false, "enhanced", "enhanced", "taa", false},
		{false, true, "enhanced", "enhanced", "taa", false},
		{true, true, "classic", "enhanced", "taa", false},
		{true, true, "enhanced", "classic", "taa", false},
		{true, true, "enhanced", "off", "taa", false},
		{true, true, "enhanced", "enhanced", "msaa_4", false},
		{true, true, "enhanced", "enhanced", "2", true},
		{true, true, "enhanced", "enhanced", "4", true},
		{true, true, "enhanced", "classic", "4", false},
		{true, true, "enhanced", "enhanced", "fsr_balanced", true},
		{true, true, "enhanced", "enhanced", "fsr_external", false},
		{true, true, "enhanced", "enhanced", "taa", true},
	} {
		s.base.Enhanced, s.edgeSupport = c.enhanced, c.supported
		s.settings["display.lighting"], s.settings["display.water"], s.settings["display.msaa"] = c.light, c.water, c.aa
		want := maps.Clone(s.settings)
		cmd, err := s.playerCommand()
		testOK(t, err)
		count := 0
		for _, kv := range cmd.Environ() {
			if path, ok := strings.CutPrefix(kv, "KJK_SHADER_DIR="); ok {
				count++
				if filepath.Dir(path) != filepath.Join(setup.root, "User") {
					t.Fatal("wrong folder")
				}
				_, err = os.Stat(filepath.Join(path, "odyssey_water.wesl"))
				testOK(t, err)
			}
		}
		full := c.enabled && (c.aa == "2" || c.aa == "4")
		if slices.Contains(cmd.Environ(), "KJK_DEPTH_PREPASS=full") != full || slices.Contains(cmd.Environ(), "KJK_DEPTH_PREPASS=none") {
			t.Fatal("depth", c)
		}
		if count > 1 || (count == 1) != c.enabled || !s.p.WaterGuard || !maps.Equal(want, s.settings) {
			t.Fatal(c, count)
		}
	}
}

func TestTransparencyIsIndependentAndPersistent(t *testing.T) {
	setup, o := testInstaller(t)
	record := installTest(t, setup, o)
	s, err := loadSession(setup.root, record)
	testOK(t, err)
	settings := maps.Clone(s.settings)
	if s.p.MergeTransparency {
		t.Fatal("old profiles should keep original draw order")
	}
	for _, merge := range []bool{true, false} {
		t.Setenv("KJK_LEGACY_BLEND_MERGE", "stale")
		s.p.MergeTransparency = merge
		testOK(t, s.store(""))
		restored, err := loadSession(setup.root, record)
		testOK(t, err)
		if !maps.Equal(restored.settings, settings) || restored.p.MergeTransparency != merge {
			t.Fatal("changed KJK settings or lost launcher option")
		}
		var values []string
		cmd, err := restored.playerCommand()
		testOK(t, err)
		for _, entry := range cmd.Environ() {
			k, v, _ := strings.Cut(entry, "=")
			if strings.EqualFold(k, "KJK_LEGACY_BLEND_MERGE") {
				values = append(values, v)
			}
		}
		want := "0"
		if merge {
			want = "1"
		}
		if !slices.Equal(values, []string{want}) {
			t.Fatal(merge, values)
		}
	}
}

func TestLayerGuardRequiresMatchingPlayerAndTAA(t *testing.T) {
	setup, o := testInstaller(t)
	record := installTest(t, setup, o)
	s, err := loadSession(setup.root, record)
	testOK(t, err)
	s.settings["display.lighting"] = "enhanced"
	s.settings["display.msaa"] = "taa"
	settings := maps.Clone(s.settings)
	t.Setenv("KJK_SPIRE_LAYER_GUARD", "on")
	s.cycleBlend()
	if !s.p.MergeTransparency || s.p.GuardTransparency || s.layerGuard() {
		t.Fatal("old player gained guard")
	}
	s.cycleBlend()
	s.guardSupport = true
	s.cycleBlend()
	if !s.p.GuardTransparency || s.p.MergeTransparency || !s.layerGuard() {
		t.Fatal("missing guard")
	}
	testOK(t, s.store(""))
	s, err = loadSession(setup.root, record)
	testOK(t, err)
	if !s.p.GuardTransparency || s.layerGuard() || !maps.Equal(s.settings, settings) {
		t.Fatal("bad downgrade")
	}
	for _, tc := range []struct {
		supported       bool
		aa, light, want string
	}{
		{false, "taa", "enhanced", "off"},
		{true, "taa", "enhanced", "on"},
		{true, "taa", "baked", "on"},
		{true, "4", "enhanced", "off"},
		{true, "2", "enhanced", "off"},
		{true, "fsr_quality", "enhanced", "on"},
		{true, "fsr_quality", "baked", "on"},
		{true, "fsr_quality", "legacy", "off"},
		{false, "fsr_quality", "enhanced", "off"},
		{true, "fsr_native", "enhanced", "off"},
		{true, "fsr_balanced", "enhanced", "off"},
		{true, "fsr_performance", "enhanced", "off"},
		{true, "fsr_ultra_performance", "enhanced", "off"},
		{true, "taa", "legacy", "off"},
		{true, "taa", "enhanced", "on"},
	} {
		s.guardSupport = tc.supported
		s.settings["display.msaa"], s.settings["display.lighting"] = tc.aa, tc.light
		cmd, err := s.playerCommand()
		testOK(t, err)
		var got []string
		strict := false
		for _, kv := range cmd.Environ() {
			key, value, _ := strings.Cut(kv, "=")
			if strings.EqualFold(key, "KJK_SHADER_DIR") {
				_, err := os.Stat(filepath.Join(value, "legacy_blend.wesl"))
				testOK(t, err)
				strict = true
			}
			if strings.EqualFold(key, "KJK_SPIRE_LAYER_GUARD") {
				got = append(got, value)
			}
		}
		if strict != (tc.want == "on") || !slices.Equal(got, []string{tc.want}) || !slices.Contains(cmd.Environ(), "KJK_LEGACY_BLEND_MERGE=0") {
			t.Fatal(tc, got)
		}
	}
	s.cycleBlend()
	if s.p.GuardTransparency || !s.p.MergeTransparency || s.layerGuard() {
		t.Fatal("did not disable guard")
	}
	s.cycleBlend()
	if s.p.MergeTransparency || s.p.GuardTransparency || !maps.Equal(settings, s.settings) {
		t.Fatal("failed to restore separate layers")
	}
}

func TestLauncherPacks(t *testing.T) {
	setup, o := testInstaller(t)
	record := installTest(t, setup, o)
	s, err := loadSession(setup.root, record)
	testOK(t, err)
	if s.settings["game.combat_mode"] != classic || !s.p.AutoCheck {
		t.Fatal("incorrect defaults")
	}
	base, err := s.layers("")
	testOK(t, err)
	if !strings.Contains(base, "App/Mods/spire-light-full") {
		t.Fatal(base)
	}
	s.p.Preset = "lite"
	s.p.Haze = false
	s.settings["game.combat_mode"] = "ja"
	s.settings["install.ja"] = filepath.Join(s.root, "JA")
	body, err := s.layers("")
	testOK(t, err)
	if strings.Contains(body, "haze") || !strings.Contains(body, "App/Variants/spire-light-lite") {
		t.Fatal(body)
	}
	s.p.AutoCheck = false
	testOK(t, s.store(body))
	s, err = loadSession(setup.root, record)
	testOK(t, err)
	if s.p.Haze || s.p.AutoCheck || s.effective().Preset != "lite" || s.settings["game.combat_mode"] != "ja" {
		t.Fatal("profile reset")
	}
	testOK(t, checkProfile(setup.root, record))
	putTest(t, filepath.Join(setup.root, runPath), "mine")
	if s.store(body) == nil || readTest(t, filepath.Join(setup.root, runPath)) != "mine" {
		t.Fatal("foreign profile lost")
	}
}

func TestOverlapUsesSelectedProfile(t *testing.T) {
	setup, o := testInstaller(t)
	record := installTest(t, setup, o)
	s, err := loadSession(setup.root, record)
	testOK(t, err)
	s.p.Haze = false
	s.p.Characters = true
	s.p.LocalModels = true
	putTest(t, filepath.Join(s.root, localPack, "Override", "pmha01.tga"), "sample")
	putTest(t, filepath.Join(s.root, "App/Variants/spire-light-lite/Override/PMHA01.TPC"), "test")
	for _, preset := range []string{"full", "lite"} {
		s.p.Preset = preset
		text, err := s.overlapReport(context.Background())
		testOK(t, err)
		if strings.Contains(text, "pmha01.tga") != (preset == "lite") {
			t.Fatal(text)
		}
	}
	s.p.Characters = false
	text, err := s.overlapReport(context.Background())
	testOK(t, err)
	if !strings.Contains(text, "Override — 0.") {
		t.Fatal(text)
	}
}

func TestCharacterImportAndReset(t *testing.T) {
	setup, o := testInstaller(t)
	record := installTest(t, setup, o)
	s, err := loadSession(setup.root, record)
	testOK(t, err)
	src := filepath.Join(filepath.Dir(setup.root), "models")
	putTest(t, filepath.Join(src, "pmha01.tga"), string([]byte{0, 0, 2, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 1, 0, 24, 0, 16, 32, 64}))
	testOK(t, s.changeModels(map[string]string{"redrob": src}, nil))
	if s.p.Geometry || !s.p.Characters || !s.p.LocalModels {
		t.Fatal("model flags")
	}
	layers, err := s.layers("")
	testOK(t, err)
	if !strings.Contains(layers, "User/Characters") {
		t.Fatal(layers)
	}
	foreign := filepath.Join(setup.root, localPack, "mine.txt")
	putTest(t, foreign, "mine")
	if s.changeModels(nil, nil) == nil || readTest(t, foreign) != "mine" {
		t.Fatal("unknown files removed")
	}
	testOK(t, os.Remove(foreign))
	testOK(t, s.changeModels(nil, nil))
	missingTest(t, filepath.Join(setup.root, localPack))
	testOK(t, checkProfile(setup.root, record))
}

func syntheticTalk(text []byte) []byte {
	data := make([]byte, 60)
	copy(data, "TLK V3.0")
	u := binary.LittleEndian.PutUint32
	u(data[12:], 1)
	u(data[16:], 60)
	u(data[20:], 1)
	u(data[52:], uint32(len(text)))
	return append(data, text...)
}
func TestCyrillicSampleAndMedia(t *testing.T) {
	setup, o := testInstaller(t)
	record := installTest(t, setup, o)
	s, err := loadSession(setup.root, record)
	testOK(t, err)
	alt := filepath.Join(filepath.Dir(s.root), "KOTOR локализация")
	for _, file := range []string{"chitin.key", "modules/demo.rim", "streamwaves/room/voice.wav", "Movies/demo.bik", "Override/font.tga", "swkotor.exe"} {
		putTest(t, filepath.Join(alt, file), "synthetic")
	}
	file := filepath.Join(alt, "dialog.tlk")
	for _, v := range []struct {
		text        []byte
		ru, unicode bool
	}{{[]byte{0xcf, 0xf0, 0xe8, 0xe2, 0xe5, 0xf2}, true, false}, {[]byte("Hello"), false, false}, {[]byte("Привет"), false, true}} {
		putTest(t, file, string(syntheticTalk(v.text)))
		got, err := localization(alt, o.K2)
		testOK(t, err)
		if got.Cyrillic != v.ru || got.UTF8 != v.unicode || !got.Voice || !got.Movies || !got.Overrides {
			t.Fatal(got)
		}
	}
	bad := syntheticTalk([]byte("abcd"))
	binary.LittleEndian.PutUint32(bad[48:], 0xffffffff)
	putTest(t, file, string(bad))
	if _, err := inspectTLK(file); err == nil {
		t.Fatal("invalid offset accepted")
	}
	s.p.RussianK1 = alt
	s.p.UseOverride = true
	if s.effective().K1 != o.K1 {
		t.Fatal("premature switch")
	}
	s.p.Russian = true
	if s.effective().K1 != alt {
		t.Fatal("wrong root")
	}
	profile, err := s.layers("")
	testOK(t, err)
	if !strings.Contains(profile, "name = \"override\"\nenabled = true") || !strings.Contains(profile, "name = \"workshop\"\nenabled = false") {
		t.Fatal(profile)
	}
}
