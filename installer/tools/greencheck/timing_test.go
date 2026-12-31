package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestTimingScript(t *testing.T) {
	for _, scene := range []string{"cost", "replay"} {
		s, err := timingScript(scene, 4321)
		if err != nil || !strings.Contains(s, "tick 4321;") || strings.Contains(s, "save") ||
			strings.Count(s, "wait 8s;") != 2 || (scene == "replay") == strings.Contains(s, "ui keys") ||
			!strings.HasSuffix(s, "dump last2; screenshot glass; quit") {
			t.Fatal(s, err)
		}
		if _, err := timingScript(scene, 0); err == nil {
			t.Fatal("zero tick accepted")
		}
	}
}

func TestTiming(t *testing.T) {
	dir := t.TempDir()
	script, err := timingScript("cost", 4321)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := json.Marshal(map[string]any{"headless": true, "script": script})
	if err != nil {
		t.Fatal(err)
	}
	put(t, dir, "manifest.json", doc)
	makeRow := func(i int) string {
		return fmt.Sprintf(`{"frame":%d,"elapsed_ms":%d,"facts":{
 "sim":{"module":"end_m01aa","tick":4321,"hash":"%s"},
 "play":{"soles_m":[30,144,0]},"rtwp":{"me":{"sim_in_combat":true,"weapon":{"drawn":true,"shown":["w_shortswrd_001","w_lngswrd_001"]}}},
 "duel":{"rules":"ja"},"blades":2,"pipelines":{"total":33,"failed":0,"waiting":0},
 "level_particles":[{"effects":"high","quads":5,"half_res_particles":0,"view_pixels":2073600}],
 "vitals":{"frames":640,"transparent_draws":{"mean":52,"n":640},"frame_ms":{"p50":12.5,"p95":14}}}}`,
			i*640, i*8000, strings.Repeat("a", 64))
	}
	for i, name := range []string{"focus1", "last1", "focus2", "last2"} {
		put(t, dir, name+".json", []byte(makeRow(i+1)))
	}
	rows, err := measure(dir, "cost", 4321)
	if err != nil || len(rows) != 2 || rows[0] != rows[1] || rows[0] != [6]string{"640", "8000", "80.00", "12.50", "14.00", "52.00"} {
		t.Fatal(rows, err)
	}
	if _, err := measure(dir, "cost", 4320); err == nil {
		t.Fatal("incorrect tick accepted")
	}
	if _, err := measure(dir, "replay", 4321); err == nil {
		t.Fatal("unexpected controls")
	}
	for _, bad := range [][2]string{
		{`"frame":2560`, `"frame":2561`}, {`"waiting":0`, `"waiting":1`}, {`"n":640`, `"n":1`},
		{"true", "false"}, {"32000", "31999"}, {`"p95":14`, `"p95":9`}, {"2073600", "0"},
		{`"half_res_particles":0`, `"half_res_particles":1`}, {`"blades":2`, `"blades":1`}, {`"blades":2`, `"blades":3`}, {"w_lngswrd_001", "other"}, {`"drawn":true`, `"drawn":false`},
		{"high", "low"}, {"ja", "classic"}, {"aaaa", "aaab"}, {"4321", "4320"}, {"144", "115"},
	} {
		body := strings.Replace(makeRow(4), bad[0], bad[1], 1)
		if body == makeRow(4) || !json.Valid([]byte(body)) {
			t.Fatal(bad)
		}
		put(t, dir, "last2.json", []byte(body))
		if _, err := measure(dir, "cost", 4321); err == nil {
			t.Error("accepted", bad)
		}
	}
}
