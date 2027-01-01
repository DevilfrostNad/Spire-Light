package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"spirelight/benchmark"
	"spirelight/compare"
)

// Run the actual launcher comparison, including the calibration pass. Hold
// the installed profile to the same byte-for-byte contract as the benchmark.
func TestLivePFHC01Portrait(t *testing.T) {
	if os.Getenv("SPIRE_LIVE_PFHC01") != "1" {
		t.Skip("set SPIRE_LIVE_PFHC01=1 and SPIRE_LIVE_ROOT to a test installation")
	}
	livePlayerHead(t, compare.PFHC01, "PFHC01-", "Героиня PFHC01")
}

func TestLivePMHB05Portrait(t *testing.T) {
	if os.Getenv("SPIRE_LIVE_PMHB05") != "1" {
		t.Skip("set SPIRE_LIVE_PMHB05=1 and SPIRE_LIVE_ROOT to a test installation")
	}
	livePlayerHead(t, compare.PMHB05, "PMHB05-", "Герой PMHB05")
}

func TestLivePFHA01Portrait(t *testing.T) {
	if os.Getenv("SPIRE_LIVE_PFHA01") != "1" {
		t.Skip("set SPIRE_LIVE_PFHA01=1 and SPIRE_LIVE_ROOT to a test installation")
	}
	livePlayerHead(t, compare.PFHA01, "PFHA01-", "Героиня PFHA01")
}

func livePlayerHead(t *testing.T, subject compare.Subject, prefix, title string) {
	t.Helper()
	root := os.Getenv("SPIRE_LIVE_ROOT")
	if !filepath.IsAbs(root) {
		t.Fatal("expected absolute installation path")
	}
	i, err := readRecord(root)
	testOK(t, err)
	testOK(t, trusted(root, i))
	testOK(t, checkProfile(root, i))
	s, err := loadSession(root, i)
	testOK(t, err)
	for _, key := range []string{configPath, prefsPath, runPath, profilePath} {
		before, err := existing(root, key)
		testOK(t, err)
		t.Cleanup(func() {
			after, err := existing(root, key)
			if err != nil || !bytes.Equal(before, after) {
				t.Errorf("comparison changed %s: %v", key, err)
			}
		})
	}
	path, err := s.runPortrait(context.Background(), subject, compare.NoUniform, func(p int, msg string) {
		t.Logf("%d%% · %s", p, msg)
	})
	testOK(t, err)
	if filepath.Dir(filepath.Dir(path)) != filepath.Join(root, "User", "Comparisons") || !strings.HasPrefix(filepath.Base(filepath.Dir(path)), prefix) {
		t.Fatal("unexpected comparison location")
	}
	html, err := os.ReadFile(path)
	testOK(t, err)
	if bytes.Count(html, []byte("data:image/png;base64,")) != 2 || !bytes.Contains(html, []byte(title)) || bytes.Contains(html, []byte("://")) {
		t.Fatal("expected two embedded portraits on an offline page")
	}
	t.Log(path)
}

// Opt-in only. Read the installed profile and use the real renderer, but
// never persist the temporary profile, change user settings or open a save.
// Keep one message loop for the whole run, including both cancellations.
func TestLiveBenchmarkLoop(t *testing.T) {
	root := os.Getenv("SPIRE_LIVE_ROOT")
	if root == "" {
		t.Skip("requires a local Spire installation and both games")
	}
	if !filepath.IsAbs(root) {
		t.Fatal("expected absolute installation path")
	}
	i, err := readRecord(root)
	testOK(t, err)
	testOK(t, trusted(root, i))
	testOK(t, checkProfile(root, i))
	s, err := loadSession(root, i)
	testOK(t, err)
	testOK(t, s.ready())
	files := map[string][]byte{}
	for _, key := range []string{configPath, prefsPath, runPath, profilePath} {
		body, err := existing(root, key)
		testOK(t, err)
		files[key] = body
	}
	s.portable60()
	s.p.Geometry = false
	s.p.Detail = modelDetail{Armor: true}
	s.settings["display.size"] = "1920x1080"
	s.settings["game.combat_mode"] = classic
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	old := current
	defer func() { current = old }()
	h := newHub(s, false)
	h.page = speed
	h.window()
	visible(h.hwnd, false)
	// Exercise a real metadata lookup alongside the first scene only
	// when requested. A manual lookup cannot install anything.
	lookup := os.Getenv("SPIRE_LIVE_LOOKUP") == "1"
	if lookup {
		h.lookup(false)
		if !h.checking || h.busy {
			t.Fatal("version check did not start in the background")
		}
	}
	const runs = 12
	completed := 0
	var run func()
	run = func() {
		n := completed + 1
		cancel := n == 4 || n == 9
		scene := benchmark.Dantooine
		if n%2 == 0 {
			scene = benchmark.EndarSpire
		}
		h.selectScene(scene)
		h.work(scene.Name(), true, func(ctx context.Context, s session, progress func(int, string)) (func(), error) {
			r, err := s.measureScene(ctx, scene, func(p int, msg string) {
				progress(p, msg)
				if cancel && p == 35 {
					h.async(h.actions[h.cancelButton])
				}
			})
			// Check on the UI thread after the production completion handler.
			// Cancellation deliberately skips the normal success callback.
			var check func()
			check = func() {
				if h.busy {
					time.AfterFunc(50*time.Millisecond, func() { h.async(check) })
					return
				}
				enabled, _, _ := user32.NewProc("IsWindowEnabled").Call(h.launch)
				if h.cancel != nil || enabled == 0 || completed+1 != n {
					t.Errorf("run %d: controls not restored", n)
				}
				if cancel {
					if !errors.Is(err, context.Canceled) || get(h.status) != "Операция отменена" {
						t.Errorf("run %d: cancellation failed: %v", n, err)
					}
					t.Logf("%d: cancelled", n)
				} else if err != nil || r.Scene != scene || !r.FSRRequested || !r.FSRReady {
					t.Errorf("run %d: %v %v", n, err, r)
				} else {
					t.Logf("%d: %s", n, r.String())
				}
				completed++
				if completed == runs || t.Failed() {
					postMsg.Call(h.hwnd, 0x10, 0, 0)
					return
				}
				run()
			}
			h.async(check)
			if errors.Is(err, context.Canceled) {
				return nil, err
			}
			return nil, nil // avoid modal dialogs in the unattended test
		})
		if !h.busy {
			t.Errorf("run %d refused before launch: %s", n, get(h.status))
			postMsg.Call(h.hwnd, 0x10, 0, 0)
		}
	}
	run()
	h.loop()
	for key, old := range files {
		body, err := existing(root, key)
		testOK(t, err)
		if !bytes.Equal(body, old) || (old == nil) != (body == nil) {
			t.Errorf("changed session file: %s", key)
		}
	}
	if h.stop != nil {
		h.stop()
	}
	if lookup {
		if h.checking {
			t.Error("version check still pending after the benchmark loop")
		} else {
			t.Log("version lookup completed")
		}
	}
	if completed != runs {
		t.Fatalf("completed %d of %d jobs", completed, runs)
	}
}

// Run the actual launcher -> benchmark -> KJK path, with no GUI changes.
// Opt in separately because this test requires working hardware ray queries.
func TestLiveLighting(t *testing.T) {
	root := os.Getenv("SPIRE_LIVE_ROOT")
	if !filepath.IsAbs(root) || os.Getenv("SPIRE_LIVE_RAYS") != "1" {
		t.Skip("requires a local Spire installation, both games and a ray-capable GPU")
	}
	i, err := readRecord(root)
	testOK(t, err)
	s, err := loadSession(root, i)
	testOK(t, err)
	if s.p.K1R || s.p.Russian || s.p.LocalModels || s.p.UseOverride {
		t.Skip("requires the base profile")
	}
	files := map[string][]byte{}
	for _, key := range []string{configPath, prefsPath, runPath, profilePath} {
		body, err := existing(root, key)
		testOK(t, err)
		files[key] = body
	}
	t.Cleanup(func() {
		for key, before := range files {
			body, err := existing(root, key)
			testOK(t, err)
			if !bytes.Equal(before, body) || (before == nil) != (body == nil) {
				t.Errorf("changed session file: %s", key)
			}
		}
	})
	s.settings["display.size"] = "1920x1080"
	s.settings["display.lighting"] = "enhanced"
	s.settings["game.combat_mode"] = classic
	s.settings["display.rt_direct"] = "auto"
	s.settings["display.rt_gi"] = "true"
	s.settings["display.rt_reflections"] = "true"
	s.settings["display.ssr"] = "full"
	s.p.LightmapGuard = true
	s.p.RoomGuard = true
	s.settings[roomFill.key] = "0.35"
	for _, scene := range []benchmark.Scene{benchmark.EndarSpire, benchmark.Dantooine} {
		for _, aa := range []string{"taa", "fsr_quality"} {
			s.setScale(aa)
			s.setUltra(true)
			r, err := s.measureScene(context.Background(), scene, nil)
			testOK(t, err)
			if !r.RaysRequested || !r.RaysActive || !r.LightmapGuard || !r.RoomGuard || (aa == "fsr_quality" && !r.FSRReady) {
				t.Fatalf("unexpected %s result: %+v", aa, r)
			}
			t.Logf("%s · %s", aa, r.String())
		}
	}
}

// Only the benchmark uses these overrides. It renders into an isolated store.
func liveBenchmarkProfile(t *testing.T, flag string) session {
	t.Helper()
	root := os.Getenv("SPIRE_LIVE_ROOT")
	if !filepath.IsAbs(root) || os.Getenv(flag) != "1" {
		t.Skip("requires a local Spire installation and " + flag + "=1")
	}
	i, err := readRecord(root)
	testOK(t, err)
	testOK(t, trusted(root, i))
	s, err := loadSession(root, i)
	testOK(t, err)
	if !s.edgeSupport || s.p.K1R || s.p.Russian || s.p.LocalModels || s.p.UseOverride {
		t.Skip("requires a supported engine with the base game profile")
	}
	files := map[string][]byte{}
	for _, key := range []string{configPath, prefsPath, runPath, profilePath} {
		body, err := existing(root, key)
		testOK(t, err)
		files[key] = body
	}
	t.Cleanup(func() {
		for key, before := range files {
			body, err := existing(root, key)
			testOK(t, err)
			if !bytes.Equal(before, body) || (before == nil) != (body == nil) {
				t.Errorf("changed session file: %s", key)
			}
		}
	})
	s.settings["display.size"] = "1280x720"
	s.settings["display.lighting"] = "enhanced"
	s.settings["display.ssr"] = "full"
	return s
}

func TestLiveTaris(t *testing.T) {
	s := liveBenchmarkProfile(t, "SPIRE_LIVE_TARIS")
	s.settings["display.msaa"] = "taa"
	s.settings["display.effects"] = "high"
	s.settings["display.shadows"] = "high"
	s.p.MergeTransparency = false
	s.p.GuardTransparency = false
	s.p.Geometry = false
	for _, mode := range []string{classic, "ja"} {
		if mode == "ja" {
			if s.settings["install.ja"] == "" {
				t.Log("JA not configured, tested Classic only")
				continue
			}
			path, err := s.academy(context.Background(), s.settings["install.ja"])
			testOK(t, err)
			s.selectAcademy(path, true)
		} else {
			s.settings["game.combat_mode"] = classic
		}
		for _, on := range []bool{false, true} {
			s.p.Detail = modelDetail{People: on, Armor: on, Weapons: on, Droids: on}
			r, err := s.measureScene(context.Background(), benchmark.Taris, nil)
			testOK(t, err)
			if r.Scene != benchmark.Taris || r.PoseMS <= 0 || r.Posed <= 0 || r.FPS <= 0 {
				t.Fatalf("unexpected Taris report for %s / %t: %+v", mode, on, r)
			}
			t.Logf("%s / %t · %s", mode, on, r.String())
		}
	}
}

// Repeat the same camera movement using temporary settings. A green
// patch is a measurement to review, not a reason to discard the run.
func TestLiveSmoke(t *testing.T) {
	s := liveBenchmarkProfile(t, "SPIRE_LIVE_SMOKE")
	if !s.guardSupport {
		t.Skip("requires native layer guard support")
	}
	s.p.Detail = modelDetail{People: true, Armor: true, Weapons: true, Droids: true}
	s.p.Portraits = true
	for _, mode := range []string{classic, "ja"} {
		if mode == "ja" {
			if s.settings["install.ja"] == "" {
				t.Log("JA not configured, tested Classic only")
				continue
			}
			path, err := s.academy(context.Background(), s.settings["install.ja"])
			testOK(t, err)
			s.selectAcademy(path, true)
		} else {
			s.settings["game.combat_mode"] = classic
		}
		for _, aa := range []string{"taa", "fsr_quality"} {
			s.settings["display.msaa"] = aa
			for _, layer := range []string{"merge", "split", "guard"} {
				s.p.MergeTransparency = layer == "merge"
				s.p.GuardTransparency = layer == "guard"
				ctx := context.Background()
				r, err := s.smokeSession().measureScene(ctx, benchmark.Smoke, nil)
				testOK(t, err)
				if r.Scene != benchmark.Smoke || r.Frames != 32 || r.FSRReady != (aa == "fsr_quality") || r.Size != "1920x1080" || r.MergeTransparency != s.p.MergeTransparency || r.GuardObserved != s.p.GuardTransparency || r.GuardTransparency != s.p.GuardTransparency {
					t.Fatalf("%s / %s / %s: unexpected smoke result: %+v", mode, aa, layer, r)
				}
				t.Logf("%s / %s / %s · %s", mode, aa, layer, r.String())
			}
		}
	}
}

func TestLiveReflections(t *testing.T) {
	s := liveBenchmarkProfile(t, "SPIRE_LIVE_REFLECTIONS")
	s.settings["game.combat_mode"] = classic
	for _, size := range []string{"1280x720", "1920x1080"} {
		s.settings["display.size"] = size
		r, err := s.compareReflections(context.Background(), nil)
		testOK(t, err)
		t.Log(r.String())
	}
}

func TestLiveMetal(t *testing.T) {
	s := liveBenchmarkProfile(t, "SPIRE_LIVE_METAL")
	s.settings["display.msaa"] = "taa"
	s.settings["display.effects"] = "high"
	s.settings["display.shadows"] = "high"
	s.settings[roomFill.key] = "0.35"
	s.settings["game.combat_mode"] = classic
	s.p.MergeTransparency, s.p.GuardTransparency = false, s.guardSupport
	s.p.Detail = modelDetail{People: true, Armor: true, Weapons: true, Droids: true}
	for _, cfg := range []struct{ room, metal bool }{
		{false, false}, {false, true}, {true, true}, {true, false},
		{true, false}, {true, true}, {false, true}, {false, false},
	} {
		s.p.RoomGuard, s.p.MetalFill = cfg.room, cfg.metal
		r, err := s.measureScene(context.Background(), benchmark.Taris, nil)
		testOK(t, err)
		if r.Scene != benchmark.Taris || r.PoseMS <= 0 || r.Posed <= 0 || r.FPS <= 0 ||
			r.RoomGuard != cfg.room || r.MetalFill != cfg.metal || r.GuardObserved != s.guardSupport {
			t.Fatalf("unexpected Taris report for %+v: %+v", cfg, r)
		}
		t.Logf("room %t / metal %t · %s", cfg.room, cfg.metal, r.String())
	}
}

func TestLiveManaan(t *testing.T) {
	s := liveBenchmarkProfile(t, "SPIRE_LIVE_WATER")
	s.settings["display.water"] = "enhanced"
	s.p.MergeTransparency, s.p.GuardTransparency = false, s.guardSupport
	s.settings["display.shadows"] = "high"
	s.settings["game.combat_mode"] = classic
	for _, aa := range []string{"taa", "fsr_quality", "4"} {
		s.settings["display.msaa"] = aa
		for _, on := range []bool{false, true} {
			s.p.LightmapGuard, s.p.RoomGuard, s.p.WaterGuard = on, on, on
			r, err := s.measureScene(context.Background(), benchmark.Manaan, nil)
			testOK(t, err)
			wantGuard := s.guardSupport && aa != "4"
			if r.GuardTransparency != wantGuard || r.GuardObserved != wantGuard || s.shaders().Layers != wantGuard {
				t.Fatalf("unexpected layer protection for %s / %t: %+v", aa, on, r)
			}
			if !r.WaterActive || r.WaterSSR != (aa != "4") || r.WaterGuard != on || (on && !r.DepthFull) || r.LightmapGuard != on || r.RoomGuard != on || (aa == "fsr_quality" && !r.FSRReady) {
				t.Fatalf("unexpected water report for %s / %t: %+v", aa, on, r)
			}
			t.Logf("%s / %t · %s", aa, on, r.String())
		}
	}
}

func TestBenchmarkPlayerRelease(t *testing.T) {
	for _, busy := range []int{0, 1, 3, 100} {
		var checks int
		var delayed time.Duration
		waitForPlayerRelease("player", func(exe string) bool {
			if exe != "player" {
				t.Fatal(exe)
			}
			checks++
			return checks <= busy
		}, func(d time.Duration) { delayed += d })
		if checks != min(busy+1, 8) || delayed > 3500*time.Millisecond || (delayed == 0) != (busy == 0) {
			t.Errorf("busy %d: %d attempts, %s delayed", busy, checks, delayed)
		}
	}
}
