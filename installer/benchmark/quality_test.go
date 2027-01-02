package benchmark

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func qualitySample(frames, ms int) Result {
	return Result{
		Scene: Taris, Size: defaults, measuredSize: defaults, Frames: frames, Samples: min(frames, 4000),
		Seconds: float64(ms) / 1000, FPS: 1000 * float64(frames) / float64(ms), MeanMS: float64(ms) / float64(frames),
		P50MS: 12, P95MS: 16, P99MS: 22, MaxMS: 40, Hitches: 1,
	}
}

func atTargetFPS(fps int) Result {
	r := qualitySample(fps*8, 8000)
	r.P50MS, r.P95MS, r.P99MS = 900/float64(fps), 1000/float64(fps), 2000/float64(fps)
	if fps < 60 {
		// At 30 and 40 FPS the p99 boundary exceeds the 33.4 ms hitch threshold.
		r.MaxMS, r.Hitches = 68, 5
	}
	return r
}

func TestTargetFPSBudgets(t *testing.T) {
	for _, fps := range []int{30, 40, 60, 90, 120} {
		edge := atTargetFPS(fps)
		if ok, err := edge.MeetsFPS(fps); !ok || err != nil {
			t.Fatal(fps, ok, err)
		}
		low, slow95, slow99 := edge, edge, edge
		low.Frames--
		low.Samples--
		low.FPS, low.MeanMS = float64(low.Frames)/8, 8000/float64(low.Frames)
		slow95.P95MS = math.Nextafter(edge.P95MS, math.Inf(1))
		slow99.P99MS = math.Nextafter(edge.P99MS, math.Inf(1))
		for _, slow := range []Result{low, slow95, slow99} {
			if ok, err := slow.MeetsFPS(fps); ok || err != nil {
				t.Fatal(fps, ok, err)
			}
		}
		if best, err := RecommendFPS([3]Result{low, edge, slow95}, fps); best != 1 || err != nil {
			t.Fatal(fps, best, err)
		}
		low.Samples--
		if best, err := RecommendFPS([3]Result{edge, edge, low}, fps); best != -1 || err == nil {
			t.Fatal("accepted incomplete interval", fps, best, err)
		}
	}
}

func TestMeets60(t *testing.T) {
	boundary := qualitySample(480, 8000)
	boundary.P95MS, boundary.P99MS = 1000.0/60, 1000.0/30
	boundary.FSRRequested, boundary.FSRReady = true, true
	if pass, err := boundary.Meets60(); !pass || err != nil {
		t.Fatal(pass, err)
	}
	slow := qualitySample(479, 8000)
	if pass, err := slow.Meets60(); pass || err != nil {
		t.Fatal(pass, err)
	}
	for _, invalid := range []func(*Result){
		func(r *Result) { r.Scene = Smoke },
		func(r *Result) { r.Size = "private-location" },
		func(r *Result) { r.measuredSize = "private-location" },
		func(r *Result) { r.FSRReady = false },
		func(r *Result) { r.FSRRequested = false },
		func(r *Result) { r.Samples-- },
	} {
		r := boundary
		invalid(&r)
		if pass, err := r.Meets60(); pass || err == nil || strings.Contains(err.Error(), "private-location") {
			t.Errorf("invalid sample: %v, %v", pass, err)
		}
	}
}

func TestRecommend60IntervalIssue(t *testing.T) {
	const ready = `"pipelines":{"total":90},"frame_gen":{"action":"disabled","generated_frames":0},"ui":{"window":[1600,900]}`
	for _, tc := range []struct {
		start, end, boundary, reason string
	}{
		{strings.Replace(ready, `"total":90`, `"total":90,"waiting":7`, 1), ready, "Начало замера", "конвейеров — 7"},
		{ready, strings.Replace(ready, "disabled", "private-location", 1), "Конец замера", "генерация кадров"},
		{ready, strings.Replace(ready, "1600,900", "1280,720", 1), "1600x900 в начале", "1280x720 в конце"},
		{ready, ready, "начале и конце", "1600x900"},
	} {
		dir := t.TempDir()
		for name, body := range map[string]string{
			"start.json": strings.Replace(before, `"facts":{`, `"facts":{`+tc.start+",", 1),
			"end.json":   strings.Replace(after, `"pipelines":{"failed":0}`, tc.end, 1),
		} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
		}
		test, err := Dantooine.readResult(dir)
		if err != nil {
			t.Fatal("legacy single run rejected", err)
		}
		pass := qualitySample(600, 8000)
		pass.Scene, test.Size = Dantooine, defaults
		got, err := Recommend60([3]Result{pass, test, pass})
		if got != -1 || err == nil || !strings.Contains(err.Error(), "Замер 2 из 3") ||
			!strings.Contains(err.Error(), tc.boundary) || !strings.Contains(err.Error(), tc.reason) ||
			strings.Contains(err.Error(), "private-location") {
			t.Errorf("missing diagnostic for %s: %d, %v", tc.reason, got, err)
		}
	}
}

func TestRecommend60Budgets(t *testing.T) {
	pass := qualitySample(600, 8000)
	boundary := qualitySample(480, 8000)
	boundary.P50MS, boundary.P95MS, boundary.P99MS = 16, 1000.0/60, 1000.0/30
	low := qualitySample(479, 8000)
	low.P50MS, low.P95MS = 16, 16.6
	slow95, slow99 := pass, pass
	slow95.P95MS = math.Nextafter(boundary.P95MS, math.Inf(1))
	slow99.P99MS = math.Nextafter(boundary.P99MS, math.Inf(1))
	for _, tc := range []struct {
		results [3]Result
		want    int
	}{
		{[3]Result{pass, pass, boundary}, 2},
		{[3]Result{pass, boundary, low}, 1},
		{[3]Result{pass, slow95, slow99}, 0},
		{[3]Result{low, slow95, slow99}, -1},
		{[3]Result{low, slow95, pass}, 2},
	} {
		if got, err := Recommend60(tc.results); err != nil || got != tc.want {
			t.Errorf("got %d, %v, want %d", got, err, tc.want)
		}
	}
}

func TestRecommend60FullAndRollingWindows(t *testing.T) {
	fast := qualitySample(5000, 8020)
	fast.P50MS, fast.P95MS, fast.P99MS, fast.MaxMS, fast.Hitches = 1.5, 2.1, 2.5, 8, 0
	for _, scene := range []Scene{Dantooine, EndarSpire, Manaan, Taris, Cantina} {
		batch := [3]Result{fast, qualitySample(680, 8001), qualitySample(600, 8000)}
		for i := range batch {
			batch[i].Scene = scene
			batch[i].FSRRequested, batch[i].FSRReady = true, true
		}
		if got, err := Recommend60(batch); err != nil || got != 2 {
			t.Fatalf("%s: %d, %v", scene.Name(), got, err)
		}
	}
}

func TestRecommend60HitchBoundary(t *testing.T) {
	// In 600 samples, p99 is at index 593. The seventh hitch reaches it.
	short := qualitySample(600, 8000)
	short.Hitches = 6
	long := short
	long.Hitches, long.P99MS = 7, 33.4
	if got, err := Recommend60([3]Result{short, long, long}); got != 0 || err != nil {
		t.Fatal(got, err)
	}
	long.Hitches = 6
	if got, err := Recommend60([3]Result{short, short, long}); got != -1 || err == nil {
		t.Fatal("accepted inconsistent p99", got, err)
	}
}

func TestRecommend60RejectsIncomparableRuns(t *testing.T) {
	pass := qualitySample(600, 8000)
	const private = "private-location"
	for name, damage := range map[string]func(*Result){
		"scene":            func(r *Result) { r.Scene = Manaan },
		"resolution":       func(r *Result) { r.Size, r.measuredSize = "1280x720", "1280x720" },
		"unconfirmed":      func(r *Result) { r.measuredSize = "" },
		"actual size":      func(r *Result) { r.measuredSize = private },
		"FSR mismatch":     func(r *Result) { r.FSRRequested, r.FSRReady = true, true },
		"FSR fallback":     func(r *Result) { r.FSRRequested = true },
		"FSR state":        func(r *Result) { r.FSRReady = true },
		"duration":         func(r *Result) { *r = qualitySample(600, 7999) },
		"timeout":          func(r *Result) { *r = qualitySample(600, int(timeout.Milliseconds())+1) },
		"one frame":        func(r *Result) { *r = qualitySample(1, 8000) },
		"seconds":          func(r *Result) { r.Seconds = math.Inf(1) },
		"sample":           func(r *Result) { r.Samples-- },
		"cap":              func(r *Result) { *r = qualitySample(5000, 8020); r.Samples = 5000 },
		"FPS":              func(r *Result) { r.FPS = 61 },
		"average":          func(r *Result) { r.MeanMS = math.NaN() },
		"median":           func(r *Result) { r.P50MS = 0 },
		"p95":              func(r *Result) { r.P95MS = math.NaN() },
		"p99":              func(r *Result) { r.P99MS = r.P95MS - 1 },
		"maximum":          func(r *Result) { r.MaxMS = math.Inf(1) },
		"missing tail":     func(r *Result) { r.P99MS, r.MaxMS, r.Hitches = 0, 0, 0 },
		"negative hitches": func(r *Result) { r.Hitches = -1 },
		"excess hitches":   func(r *Result) { r.Hitches = r.Samples + 1 },
		"missing hitches":  func(r *Result) { r.MaxMS, r.Hitches = 33.4, 0 },
		"false hitches":    func(r *Result) { r.MaxMS = 33.39 },
	} {
		batch := [3]Result{pass, pass, pass}
		damage(&batch[1])
		if got, err := Recommend60(batch); got != -1 || err == nil || strings.Contains(err.Error(), private) {
			t.Errorf("%s: %d, %v", name, got, err)
		}
	}
	for _, invalid := range []Result{
		{Scene: Smoke, Size: defaults, measuredSize: defaults}, {Scene: Scene(-1), Size: defaults, measuredSize: defaults},
		{Size: private, measuredSize: private},
		{Size: "", measuredSize: ""}, {Size: "16x8193", measuredSize: "16x8193"},
	} {
		bad := pass
		bad.Scene, bad.Size, bad.measuredSize = invalid.Scene, invalid.Size, invalid.measuredSize
		if got, err := Recommend60([3]Result{bad, bad, bad}); got != -1 || err == nil || strings.Contains(err.Error(), private) {
			t.Errorf("accepted invalid scene or resolution: %d, %v", got, err)
		}
	}
}
