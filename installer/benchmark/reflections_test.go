package benchmark

import (
	"strings"
	"testing"
)

func TestReflectionSampleSize(t *testing.T) {
	var s snapshot
	if size, issue := sampleInterval(s, s); size != "" || issue != "" {
		t.Fatal("changed legacy result")
	}
	zero := 0
	f := &s.Facts
	f.UI.Window = []float64{1920, 1080}
	f.Pipelines.Total = 100
	f.FrameGen.Action = "disabled"
	f.FrameGen.Generated = &zero
	if size, issue := sampleInterval(s, s); size != "1920x1080" || issue != "" {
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
		if size, issue := sampleInterval(s, sample); size != "" || !strings.Contains(issue, "Конец замера") {
			t.Errorf("accepted %s", bad)
		}
	}
}
