package benchmark

import (
	"math"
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
