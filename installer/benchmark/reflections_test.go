package benchmark

import "testing"

func TestReflectionSampleSize(t *testing.T) {
	var s snapshot
	if s.sampleSize() != "" {
		t.Fatal("accepted missing result")
	}
	zero := 0
	f := &s.Facts
	f.UI.Window = []float64{1920, 1080}
	f.Pipelines.Total = 100
	f.FrameGen.Action = "disabled"
	f.FrameGen.Generated = &zero
	if s.sampleSize() != "1920x1080" {
		t.Fatal("missing full-size report")
	}
	for _, bad := range []string{"waiting", "failed", "generated", "action", "missing", "size"} {
		sample := s
		x := &sample.Facts
		switch bad {
		case "waiting":
			x.Pipelines.Waiting = 1
		case "failed":
			x.Pipelines.Failed = 1
		case "generated":
			one := 1
			x.FrameGen.Generated = &one
		case "action":
			x.FrameGen.Action = "active"
		case "missing":
			x.FrameGen.Generated = nil
		case "size":
			x.UI.Window = []float64{720}
		}
		if sample.sampleSize() != "" {
			t.Errorf("accepted %s", bad)
		}
	}
}
