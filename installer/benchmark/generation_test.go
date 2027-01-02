package benchmark

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

// Model a 150% desktop. The UI width is deliberately not the physical width.
func generationPoint(t *testing.T, enabled, end bool) snapshot {
	t.Helper()
	const dump = `{
		"frame":400, "elapsed_ms":7000, "facts":{
			"sim":{"module":"end_m01aa","tick":600,"source":"live","cap_hits":0,"script_faults":[],"dropped_ms":3},
			"duel":{"rules":"advanced"},"rtwp":{"mode":"kjk.kotor.classic_rtwp"},
			"ui":{"screens":[],"window":[853.3333,480]},"photo":{"on":false},
			"pipelines":{"total":249,"waiting":0,"failed":0},
			"display":{"mode":"Windowed","physical":[1280,720],"frame_limit":null,
				"present":"AutoNoVsync","antialias":"fsr_quality"},
			"camera_frame":{"camera_at":[607.27,712.18,25.9],"view":[0,90,0],"fov":80},
			"render_adapter":{"backend":"Vulkan","name":"private-adapter","driver":"01"},
			"external_upscalers":{"dlss_nr":false,"dlss_fg":false,"optiscaler":false},
			"fsr":{"holds_context":true,"state":"ready","failures":0,"fallback":null},
			"frame_gen":{"wanted":true,"supported":true,"presenter_attached":true,
				"state":"ready","action":"generate","failures":0,"reason":null,
				"generated_frames":182,"bypass_frames":121,"reset_frames":6,
				"presented_fps":118.09,"present_p95_ms":9.73},
			"latency":{"frame_gen":true,"method":"latency-method",
				"present_fg_off":{"count":1200,"p95":19.1568},"present_fg_on":{"count":783,"p95":44.3948}},
			"vitals":{"frames":605,"views":{"mean":2},"frame_ms":{"p50":12.46,"p95":16.3255,
				"p99":22.3591,"max":183.89,"hitches":1}}
		}}`
	var s snapshot
	if err := json.Unmarshal([]byte(dump), &s); err != nil {
		t.Fatal(err)
	}
	g := &s.Facts.FrameGen
	if !enabled {
		g.State, g.Action = "disabled", "disabled"
		*g.Wanted, *g.Attached, *s.Facts.Latency.Enabled = false, false, false
		*g.Generated, *g.Bypass, *g.Resets = 0, 0, 0
		g.PresentedFPS, g.PresentP95MS = 0, 0
		s.Facts.Vitals.Frames = 858
		times := &s.Facts.Vitals.FrameMS
		times.P50, times.P95, times.P99, times.Max, *times.Hitches = 9.17, 11.324, 13.035, 15.29, 0
	}
	if end {
		s.Frame += s.Facts.Vitals.Frames
		s.Facts.Sim.Tick += 990
		s.Elapsed += 8038
		if enabled {
			s.Elapsed += 9
			*g.Generated, *g.Resets, *s.Facts.Sim.Dropped = 786, 7, 121
			g.PresentedFPS, g.PresentP95MS = 147.161, 7.4164
		}
	}
	return s
}

func generationResults(t *testing.T, offDir, onDir string) (Result, Result) {
	t.Helper()
	read := func(path string, pass FramePass) Result {
		r, err := EndarSpire.readMeasurement(path, pass, "fsr_quality")
		if err != nil {
			t.Fatal(err)
		}
		r.Size, r.FSRRequested = "1280x720", true
		return r
	}
	return read(offDir, WindowBase), read(onDir, WindowGenerated)
}

func generationPair(t *testing.T) (Result, Result) {
	t.Helper()
	dump := func(enabled bool) string {
		dir := t.TempDir()
		for i, name := range []string{"start.json", "end.json"} {
			data, err := json.Marshal(generationPoint(t, enabled, i == 1))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
				t.Fatal(err)
			}
		}
		return dir
	}
	return generationResults(t, dump(false), dump(true))
}

func TestGenerationReport(t *testing.T) {
	off, on := generationPair(t)
	g := on.Generation
	if g.Mode != "classic" || g.Generated != 604 || g.Resets != 1 || g.Bypass != 0 ||
		g.DroppedMS != 118 || g.PresentedFPS != 147.161 || g.PresentP95MS != 7.4164 ||
		g.LatencyP95MS != 44.3948 || off.Generation.LatencyP95MS != 19.1568 {
		t.Fatalf("wrong interval or rolling statistics: %+v", g)
	}
	report, err := GenerationReport(off, on, 60)
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"1280×720", "106,74 → 75,18", "19,16 → 44,39", "604", "147,16",
		"Сбросов генерации — 1", "в обоих замерах", "0 → 118 мс"} {
		if !strings.Contains(report, text) {
			t.Fatalf("missing %q in %s", text, report)
		}
	}
	lines := strings.Split(report, "\n")
	if len(lines) > 10 || strings.Contains(report, "private-adapter") {
		t.Fatal(report)
	}
	for _, line := range lines {
		if utf8.RuneCountInString(line) > 75 {
			t.Fatal(line)
		}
	}
	// The panel reports >120 presented FPS. Neither base rate meets 120.
	if text, err := GenerationReport(off, on, 120); err != nil || !strings.Contains(text, "не достигнута") {
		t.Fatal(text, err)
	}
	on.P95MS = 18
	if text, err := GenerationReport(off, on, 60); err != nil || !strings.Contains(text, "только без генерации") {
		t.Fatal(text, err)
	}
}

func TestGenerationInvalidPair(t *testing.T) {
	off, on := generationPair(t)
	if _, err := GenerationReport(off, on, 59); err == nil {
		t.Fatal("unsupported target")
	}
	if _, err := GenerationReport(on, off, 60); err == nil {
		t.Fatal("reversed pair")
	}
	for i, mutate := range []func(*Result){
		func(r *Result) { r.Scene = Dantooine },
		func(r *Result) { r.GuardObserved = true },
		func(r *Result) { r.Generation.Mode = "ja" },
		func(r *Result) { r.Generation.AA = "fsr_native" },
		func(r *Result) { r.Generation.window.at[0]++ },
		func(r *Result) { r.Generation.window.latency = "other" },
		func(r *Result) { r.Generation.window.adapter.Backend = "other" },
		func(r *Result) { r.Generation.PresentedFPS = math.NaN() },
		func(r *Result) { r.Generation.Generated = 0 },
		func(r *Result) { r.Generation = GenerationSample{} },
		func(r *Result) { r.FSRReady = false },
		func(r *Result) { r.Frames++ },
		func(r *Result) { r.Size = defaults },
	} {
		bad := on
		mutate(&bad)
		if _, err := GenerationReport(off, bad, 60); err == nil {
			t.Fatalf("accepted mismatch %d", i)
		}
	}
}

func TestGenerationChecksBothBoundaries(t *testing.T) {
	for i, mutate := range []func(*snapshot){
		func(s *snapshot) { s.Facts.Display.Physical = nil },
		func(s *snapshot) { s.Facts.Display.Physical[0]++ },
		func(s *snapshot) { s.Facts.Display.Mode = "Fullscreen" },
		func(s *snapshot) { s.Facts.Display.Antialias = "fsr_balanced" },
		func(s *snapshot) { s.Facts.Display.Limit = json.RawMessage("60") },
		func(s *snapshot) { s.Facts.Sim.Module = "tar_m02ac" },
		func(s *snapshot) { s.Facts.Camera.View[1]++ },
		func(s *snapshot) { s.Facts.UI.Screens = []string{"equip"} },
		func(s *snapshot) { s.Facts.Duel.Rules = "ja" },
		func(s *snapshot) { s.Facts.Pipelines.Waiting = 1 },
		func(s *snapshot) { s.Facts.FSR.HoldsContext = false },
		func(s *snapshot) { *s.Facts.External.OptiScaler = true },
		func(s *snapshot) { *s.Facts.External.DLSSFG = true },
		func(s *snapshot) { *s.Facts.Latency.Enabled = false },
		func(s *snapshot) { s.Facts.Latency.On.Count = 0 },
		func(s *snapshot) { s.Facts.Sim.Dropped = nil },
		func(s *snapshot) { s.Facts.FrameGen.Generated = nil },
		func(s *snapshot) { *s.Facts.FrameGen.Supported = false },
		func(s *snapshot) { s.Facts.FrameGen.State = "failed" },
		func(s *snapshot) { s.Facts.FrameGen.Action = "unfocused" },
		func(s *snapshot) { *s.Facts.FrameGen.Attached = false },
		func(s *snapshot) { *s.Facts.FrameGen.Failures = 1 },
		func(s *snapshot) { (*s.Facts.FrameGen.Bypass)++ },
		func(s *snapshot) { *s.Facts.FrameGen.Generated = 0 },
		func(s *snapshot) { s.Facts.FrameGen.PresentedFPS = 0 },
	} {
		for _, start := range []bool{true, false} {
			a, b := generationPoint(t, true, false), generationPoint(t, true, true)
			if start {
				mutate(&a)
			} else {
				mutate(&b)
			}
			if _, err := measureGeneration(a, b, true, "fsr_quality"); err == nil {
				t.Fatalf("accepted invalid sample %d, start=%t", i, start)
			}
		}
	}
}

func TestGenerationJATaa(t *testing.T) {
	a, b := generationPoint(t, false, false), generationPoint(t, false, true)
	for _, s := range []*snapshot{&a, &b} {
		s.Facts.Duel.Rules, s.Facts.RTWP.Mode = "ja", json.RawMessage("null")
		s.Facts.Display.Antialias = "taa"
		s.Facts.FSR.State, s.Facts.FSR.HoldsContext = "starting", false
	}
	if g, err := measureGeneration(a, b, false, "taa"); err != nil || g.Mode != "ja" || g.Generated != 0 {
		t.Fatal(g, err)
	}
	*b.Facts.FrameGen.Generated = 1
	if _, err := measureGeneration(a, b, false, "taa"); err == nil {
		t.Fatal("accepted generated frames in baseline")
	}
}

// Optional read-only check of the recorded 720p Classic FSR Quality pair.
func TestRecordedGenerationPair(t *testing.T) {
	offDir, onDir := os.Getenv("SPIRE_FG_OFF_DIR"), os.Getenv("SPIRE_FG_ON_DIR")
	if offDir == "" && onDir == "" {
		t.Skip("no recorded FG pair")
	}
	if offDir == "" || onDir == "" {
		t.Fatal("set both SPIRE_FG_OFF_DIR and SPIRE_FG_ON_DIR")
	}
	off, on := generationResults(t, offDir, onDir)
	report, err := GenerationReport(off, on, 60)
	if err != nil {
		t.Fatal(err)
	}
	t.Log(report)
}
