package main

import (
	"fmt"
	"io"
	"strings"
	"testing"

	"spirelight/internal/green"
)

func TestSmokeManifestVersions(t *testing.T) {
	for _, test := range []struct {
		cmd      string
		accepted bool
	}{
		{green.Script(), true},
		{green.LegacyScript(), true},
		{strings.Replace(green.Script(), "== 0", "== 1", 1), false},
		{strings.Replace(green.LegacyScript(), "tick 375", "tick 376", 1), false},
	} {
		dir := t.TempDir()
		put(t, dir, "manifest.json", []byte(fmt.Sprintf(`{"headless":true,"script":%q}`, test.cmd)))
		if (particleManifest(dir, green.Script()) == nil) != test.accepted {
			t.Fatal("smoke manifest version")
		}
		if particleManifest(dir, "wait world; quit") == nil {
			t.Fatal("smoke script accepted for a different scene")
		}
	}
}

func TestSmokeScript(t *testing.T) {
	s, err := commands("smoke")
	if err != nil || strings.Count(s, "tick ") != 32 || strings.Count(s, "screenshot p") != 32 || strings.Count(s, "dump p") != 32 || strings.Count(s, "camera ") != 25 || strings.Contains(s, "anim ") || strings.Contains(s, "save") {
		t.Fatal(err, s)
	}
	for _, part := range []string{"tick 375; wait 30f;", "wait 36f; await /pipelines/waiting == 0 15s; wait 10f; dump p0;", "tick 431; wait 10f; dump p7;",
		"tick 527; camera 21.35 20.25 0.08 35 -4 38;", "tick 535; camera 21.35 20.25 0.08 35 -4 38;",
		"tick 623; camera 21.35 20.25 0.08 13 -4 38; wait 10f; dump p31; screenshot p31; quit"} {
		if !strings.Contains(s, part) {
			t.Fatal(part)
		}
	}
	dir := t.TempDir()
	put(t, dir, "manifest.json", []byte(`{"headless":true,"script":"wait world; quit"}`))
	if _, err := smokeReport(io.Discard, dir, 250, 8); err == nil || !strings.Contains(err.Error(), "sequence") {
		t.Fatal(err)
	}
}

func TestSmokeRequiresLiveParticles(t *testing.T) {
	dir := t.TempDir()
	raw := fmt.Sprintf(`{"frame":20,"facts":{"sim":{"module":"end_m01aa","tick":375,"hash":"%s","source":"live"},"duel":{"rules":"ja"},"pipelines":{"total":33,"failed":0,"waiting":0},"level_particles":[{"samples":1,"effects":"high","quads":5,"half_res_particles":0,"view_pixels":2073600}]}}`, strings.Repeat("b", 64))
	put(t, dir, "p0.json", []byte(raw))
	if _, err := particleState(dir, "p0", 375, 0, "live", true); err != nil {
		t.Fatal(err)
	}
	for _, p := range [][2]string{{"live", "replay"}, {"375", "376"}, {"high", "low"}, {`"quads":5`, `"quads":0`}, {"2073600", "0"}, {`"failed":0`, `"failed":1`}, {"end_m01aa", "tar_m02ac"}} {
		put(t, dir, "p0.json", []byte(strings.Replace(raw, p[0], p[1], 1)))
		if _, err := particleState(dir, "p0", 375, 0, "live", true); err == nil {
			t.Fatal(p)
		}
	}
}
