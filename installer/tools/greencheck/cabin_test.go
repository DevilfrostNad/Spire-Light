package main

import (
	"fmt"
	"io"
	"strings"
	"testing"
)

func TestCabinCommands(t *testing.T) {
	text, err := commands("cabin")
	if err != nil || strings.Count(text, "screenshot p") != 32 || strings.Count(text, "ui reply 1;") != 3 || strings.Contains(text, "save") || strings.Contains(text, "tick ") {
		t.Fatal(err, text)
	}
	for _, part := range []string{"ui press BTN_DONE", "ui portrait 2", "ui target end_door01", "ui act;", "0.08 43 -4 38; wait 8f; dump p15", "0.08 13 -4 38; wait 8f; dump p31"} {
		if !strings.Contains(text, part) {
			t.Fatal(part)
		}
	}
}

func TestCabinRequiresPartyAndHandoff(t *testing.T) {
	for _, rules := range []string{"advanced", "ja"} {
		dir := t.TempDir()
		mode := "null"
		if rules == "advanced" {
			mode = `"kjk.kotor.classic_rtwp"`
		}
		values := []string{
			`"lead":{"party":[0]},"ui":{"screens":["party"]}`,
			`"lead":{"party":[0,10]},"dialogue":{"dialog":"end_trask01","entry":43,"answering":false}`,
			`"lead":{"party":[0,10]},"dialogue":{"dialog":"end_trask01","entry":43,"answering":true}`,
			`"lead":{"party":[0,10]}`,
			`"lead":{"party":[10,0],"leading":10},"target":{"object":{"tag":"end_door01"}}`,
			`"lead":{"party":[10,0],"leading":10},"dialogue":{"dialog":"end_trask01","entry":39,"answering":true}`,
			`"lead":{"party":[0,10]}`,
		}
		state := map[string]string{}
		for i, name := range []string{"party", "joined", "reply", "scene", "trask", "unlocked", "hero"} {
			raw := fmt.Sprintf(`{"facts":{"sim":{"module":"end_m01aa","source":"live","tick":%d,"script_faults":[]},"duel":{"rules":%q},"rtwp":{"mode":%s},%s}}`, i+1, rules, mode, values[i])
			state[name] = raw
			put(t, dir, name+".json", []byte(raw))
		}
		if r, tick, err := cabinRoute(dir); err != nil || r != rules || tick != 7 {
			t.Fatal(r, tick, err)
		}
		for _, q := range [][3]string{{"trask", "end_door01", "other"}, {"hero", "[0,10]", "[10,0]"}, {"unlocked", "39", "38"}, {"joined", "live", "replay"}, {"reply", "true", "false"}, {"scene", `"tick":4`, `"tick":3`}, {"trask", `"leading":10`, `"leading":0`}, {"party", "[]", "[1]"}} {
			raw := state[q[0]]
			put(t, dir, q[0]+".json", []byte(strings.Replace(raw, q[1], q[2], 1)))
			if _, _, err := cabinRoute(dir); err == nil {
				t.Fatal(q)
			}
			put(t, dir, q[0]+".json", []byte(raw))
		}
		put(t, dir, "manifest.json", []byte(fmt.Sprintf(`{"headless":true,"script":%q}`, cabinScript())))
		raw := fmt.Sprintf(`{"frame":20,"facts":{"sim":{"module":"end_m01aa","tick":8,"hash":"%s","source":"live"},"duel":{"rules":%q},"pipelines":{"total":33,"failed":0,"waiting":0},"level_particles":[{"samples":1,"effects":"high","quads":5,"half_res_particles":0,"view_pixels":921600}]}}`, strings.Repeat("a", 64), rules)
		for _, p := range [][2]string{{"live", "replay"}, {`"tick":8`, `"tick":7`}, {"high", "low"}, {`"quads":5`, `"quads":0`}, {"921600", "2073600"}, {`"waiting":0`, `"waiting":1`}} {
			put(t, dir, "p0.json", []byte(strings.Replace(raw, p[0], p[1], 1)))
			if _, err := cabinReport(io.Discard, dir, 250, 8); err == nil || !strings.HasPrefix(err.Error(), "p0:") || strings.Contains(err.Error(), "png") {
				t.Fatal(p, err)
			}
		}
	}
}
