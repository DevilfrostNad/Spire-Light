package shading

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestShadowDetailShader(t *testing.T) {
	// Exact dev.17 shader tested in game, including both UI paths.
	if got := fmt.Sprintf("%x", sha256.Sum256(rolloff)); got != "5fb0dab20c74a816251396be3c35a9ac1fc4fe1838168c1b5f44887d13529ab4" {
		t.Fatal("unexpected shadow detail shader", got)
	}
	notice, err := os.ReadFile("rolloff.LICENSE.txt")
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(notice)) != "34aff51a7ba533c3509049680ef8dc37b5f1cf7aef7e83d9ea5ca74f0838b4e0" {
		t.Fatal("missing or changed KJK notice", err)
	}
	if bytes.Count(rolloff, []byte("tonemap_rgb(in.uv, drawn.rgb,")) != 2 ||
		bytes.Count(rolloff, []byte("agx(spire_local_light(linear, uv, exposure), false)")) != 1 ||
		!bytes.Contains(rolloff, []byte("agx(linear, true)")) {
		t.Fatal("expected only the regular AgX branch to use local detail")
	}
}

func TestShadowDetailFolder(t *testing.T) {
	base := t.TempDir()
	plain := func(os.FileInfo) bool { return false }
	env := []string{"KJK_LEGACY_BLEND_MERGE=0", "KJK_SPIRE_LAYER_GUARD=on"}
	attach := func(g Guards) string {
		t.Helper()
		cmd := exec.Cmd{Env: slices.Clone(env)}
		if err := g.Attach(&cmd, base, plain); err != nil {
			t.Fatal(err)
		}
		if g == (Guards{}) {
			if !slices.Equal(cmd.Env, env) {
				t.Fatal("default settings attached a shader")
			}
			return ""
		}
		folder := strings.TrimPrefix(cmd.Env[len(env)], "KJK_SHADER_DIR=")
		want := append(slices.Clone(env), "KJK_SHADER_DIR="+folder)
		if g.Water && g.FullDepth {
			want = append(want, "KJK_DEPTH_PREPASS=full")
		}
		if !slices.Equal(cmd.Env, want) {
			t.Fatal("unexpected shader environment", cmd.Env)
		}
		return folder
	}
	attach(Guards{})
	solo := Guards{ShadowDetail: true}
	folder := attach(solo)
	if !matches(folder, []shader{{rolloffName, rolloff}}, plain) {
		t.Fatal("standalone shadow detail changed other shaders")
	}
	// Keep the pre-existing directory hash and all five shader bodies.
	g := Guards{Lightmap: true, Room: true, Water: true, FullDepth: true, Layers: true, Flashes: true}
	before := attach(g)
	flash, err := flashSource()
	if err != nil {
		t.Fatal(err)
	}
	old := []shader{{fileName, source}, {ambientName, ambient}, {waterName, water}, {layersName, layers}, {lightingName, flash}}
	if filepath.Base(before) != "Spire-Lighting-f4dbadf2d174a37e5905" || !matches(before, old, plain) {
		t.Fatal("existing shader combination changed")
	}
	g.ShadowDetail = true
	after := attach(g)
	if after == before || !matches(after, append(old, shader{rolloffName, rolloff}), plain) {
		t.Fatal("unexpected combined shader folder")
	}
	g.ShadowDetail = false
	if attach(g) != before || !matches(before, old, plain) {
		t.Fatal("disabling shadow detail changed another shader")
	}
	path := filepath.Join(folder, rolloffName)
	modified := bytes.Clone(rolloff)
	modified[0] ^= 1
	if err := os.WriteFile(path, modified, 0600); err != nil {
		t.Fatal(err)
	}
	var cmd exec.Cmd
	if err := solo.Attach(&cmd, base, plain); err == nil || cmd.Env != nil || !matchesSource(path, modified, plain) {
		t.Fatal("accepted or overwrote an edited shader")
	}
}

func TestShadowDetailResponse(t *testing.T) {
	// Four equally bright neighbours on a grayscale ramp.
	response := func(level, neighbour float32) float32 {
		ramp := func(lo, hi float32) float32 {
			x := min(1, max(0, (level-lo)/(hi-lo)))
			return x * x * (3 - 2*x)
		}
		local := 0.5*level + 0.5*min(neighbour, 3*level+0.001)
		weight := ramp(0.00018, 0.0012) * (1 - ramp(0.015, 0.10))
		return level * (1 + 1.8*weight/(1+128*local))
	}
	for _, near := range []float32{0, 0.001, 0.01, 0.1, 200} {
		var previous float32
		for i := 0; i <= 1200; i++ {
			level := float32(i) / 10000
			got := response(level, near)
			if i > 0 && got <= previous || (level <= 0.00018 || level >= 0.1) && got != level {
				t.Fatal("reversed gradient or altered black/highlight", near, level, got)
			}
			previous = got
		}
	}
	if response(0.002, 0.002) <= 0.004 || response(0.002, 1) != response(0.002, 60000) {
		t.Fatal("unexpected detail gain or unbounded influence of nearby lamps")
	}
}
