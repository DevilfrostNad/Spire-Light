package main

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"spirelight/discover"
)

func TestLightControlsIndependent(t *testing.T) {
	for _, row := range append(slices.Clone(colourRows), rayRows...) {
		s := session{settings: discover.Settings("high")}
		delete(s.settings, row.key)
		s.settings["game.combat_mode"] = "ja"
		s.settings["display.lighting"] = "baked"
		values := maps.Clone(s.settings)
		if s.lightValue(row) != row.initial || !maps.Equal(values, s.settings) || len(row.values) != len(row.labels) || !slices.Contains(row.values, row.initial) {
			t.Fatal(row)
		}
		for j, v := range row.values {
			s.settings[row.key] = v
			values[row.key] = row.values[(j+1)%len(row.values)]
			s.cycleLight(row)
			if row.label(v) != row.labels[j] || !maps.Equal(values, s.settings) {
				t.Fatalf("%s changed other settings", row.key)
			}
		}
	}
	s := session{settings: discover.Settings("lite")}
	s.settings["display.water"] = "classic"
	s.settings["display.exposure_bias"] = "-0.6"
	s.settings["display.bloom"] = "0.00"
	s.settings["display.tonemap"] = "aces"
	s.settings["display.ssr_strength"] = "1.50"
	want := maps.Clone(s.settings)
	want["display.exposure_bias"] = "0.0"
	want["display.bloom"] = "1.00"
	want["display.tonemap"] = "agx"
	s.resetColour()
	if !maps.Equal(want, s.settings) {
		t.Fatal(s.settings)
	}
}

func TestUltraDoesNotReplaceAAOrLighting(t *testing.T) {
	for _, aa := range []string{"taa", "fsr_quality", "msaa_4", "external", ""} {
		for _, lighting := range []string{"classic", "baked", "enhanced"} {
			s := session{settings: discover.Settings("high")}
			s.settings["display.msaa"] = aa
			s.settings["display.lighting"] = lighting
			s.settings["display.rt_gi"] = "true"
			want := maps.Clone(s.settings)
			s.setUltra(true)
			if lighting != "classic" && (aa == "taa" || aa == "fsr_quality") {
				want["display.shadows"] = "ultra"
			}
			if !maps.Equal(s.settings, want) {
				t.Fatal(aa, lighting, s.settings)
			}
			s.setUltra(false)
			want["display.shadows"] = "high"
			if !maps.Equal(s.settings, want) {
				t.Fatal(s.settings)
			}
		}
	}
}

func TestEdgeOptionsMatchTheInstalledEngine(t *testing.T) {
	setup, o := testInstaller(t)
	i := installTest(t, setup, o)
	s, err := loadSession(setup.root, i)
	testOK(t, err)
	s.p.Edges = discover.EdgeFilters{SSR: true, Contact: true}
	testOK(t, s.store(""))
	if s.edgeSupport || s.edgeFilters() != (discover.EdgeFilters{}) {
		t.Fatal("original engine has no filters")
	}
	path := filepath.Join(setup.root, "App", "Engine", "SPIRE-ENGINE.json")
	data, err := os.ReadFile(path)
	testOK(t, err)
	var m map[string]string
	testOK(t, json.Unmarshal(data, &m))
	m["edges_sha256"] = edgePatch
	m["spire"] = edgeVersion
	write := func() {
		body, err := json.Marshal(m)
		testOK(t, err)
		testOK(t, os.WriteFile(path, body, 0600))
	}
	write()
	if supportsEdges(setup.root, i) {
		t.Fatal("unrecorded edit accepted")
	}
	i.Files["Engine/SPIRE-ENGINE.json"], err = fileDigest(path)
	testOK(t, err)
	s, err = loadSession(setup.root, i)
	testOK(t, err)
	if !s.edgeSupport || !s.p.Edges.SSR || !s.p.Edges.Contact {
		t.Fatal("expected filters on supported engine")
	}
	for _, name := range []string{"KJK_SPIRE_SSR_EDGES", "KJK_SPIRE_CONTACT_EDGES"} {
		t.Setenv(name, "stale")
	}
	s.p.Edges.Contact = false
	var flags []string
	cmd, err := s.playerCommand()
	testOK(t, err)
	for _, entry := range cmd.Environ() {
		if strings.Contains(entry, "_EDGES=") {
			flags = append(flags, entry)
		}
	}
	slices.Sort(flags)
	if !slices.Equal(flags, []string{"KJK_SPIRE_CONTACT_EDGES=off", "KJK_SPIRE_SSR_EDGES=on"}) {
		t.Fatal(flags)
	}
	i.PlayerSHA = strings.Repeat("0", 64)
	if supportsEdges(setup.root, i) {
		t.Fatal("mismatched player")
	}
}
