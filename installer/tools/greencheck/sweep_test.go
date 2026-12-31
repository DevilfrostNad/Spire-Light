package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestSweepCommands(t *testing.T) {
	for _, bad := range []int{-1, 0, 2147483647} {
		if _, err := sweepScript(bad); err == nil {
			t.Fatal(bad)
		}
	}
	s, err := sweepScript(320)
	if err != nil || !strings.HasPrefix(s, "wait world; tick 320; camera ") || strings.Count(s, "screenshot ") != 48 || strings.Count(s, "dump ") != 48 || strings.Count(s, "camera ") != 37 || !strings.HasSuffix(s, "tick 696; camera 35.05 160.15 1.59 145 1 78; wait 10f; dump sweep48; screenshot sweep48; quit") || strings.Contains(s, "save") {
		t.Fatal(err, s)
	}
}

func TestSweepRequiresReplayAndCombat(t *testing.T) {
	dir := t.TempDir()
	const file = "sweep03"
	raw := fmt.Sprintf(`{"frame":20,"facts":{"sim":{"module":"end_m01aa","tick":336,"hash":"%s","source":"replay","replay_matched":null},"play":{"soles_m":[30,144,0]},"rtwp":{"me":{"sim_in_combat":true}},"duel":{"rules":"ja"},"pipelines":{"total":33,"failed":0,"waiting":0},"level_particles":[{"samples":1,"effects":"high","quads":5,"half_res_particles":0,"view_pixels":2073600}]}}`, strings.Repeat("b", 64))
	put(t, dir, file+".json", []byte(raw))
	if _, err := sweepState(dir, file, 336, 19, true); err != nil {
		t.Fatal(err)
	}
	if _, err := sweepState(dir, file, 337, 19, true); err == nil {
		t.Fatal("wrong tick")
	}
	if _, err := sweepState(dir, file, 336, 20, true); err == nil {
		t.Fatal("duplicate frame")
	}
	put(t, dir, file+".json", []byte(strings.Replace(raw, `"quads":5`, `"quads":0`, 1)))
	if _, err := sweepState(dir, file, 336, 19, true); err == nil {
		t.Fatal("empty combat view")
	}
	if _, err := sweepState(dir, file, 336, 19, false); err != nil {
		t.Fatal("empty view through glass", err)
	}
	put(t, dir, file+".json", []byte(strings.Replace(raw, `"quads":5,`, "", 1)))
	if _, err := sweepState(dir, file, 336, 19, false); err == nil {
		t.Fatal("missing count is not evidence of an empty view")
	}
	for _, pair := range [][2]string{{"replay\"", "tour\""}, {"null", "false"}, {"true", "false"}, {`"ja"`, `"classic"`}, {"2073600", "921600"}, {`"samples":1`, `"samples":4`}, {`"waiting":0`, `"waiting":1`}} {
		put(t, dir, file+".json", []byte(strings.Replace(raw, pair[0], pair[1], 1)))
		if _, err := sweepState(dir, file, 336, 19, true); err == nil {
			t.Fatal(pair)
		}
	}
}
