package shading

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestLiveWaterShader(t *testing.T) {
	// The test-only frozen clock would stop translucent water during play.
	if got := fmt.Sprintf("%x", sha256.Sum256(water)); got != "fb7a40aae5b047bfe404bae43eb9b53c79c149d464278d23fcf4b835af10f4ab" ||
		!bytes.Contains(water, []byte("let water_time = select(globals.time, spire_ocean_time(), is_opaque_water);")) {
		t.Fatal("water shader differs from the live version tested in game", got)
	}
}

func TestStrictLayersRequireNativeGuard(t *testing.T) {
	if got := fmt.Sprintf("%x", sha256.Sum256(layers)); got != "9026d70bc775e394de9dcad36137abc41e5ec9749128862902bd08b5a38d7a7c" {
		t.Fatal(got)
	}
	base := t.TempDir()
	plain := func(os.FileInfo) bool { return false }
	for _, env := range [][]string{nil, {}, {"KJK_LEGACY_BLEND_MERGE=0"}, {"KJK_SPIRE_LAYER_GUARD=on"}, {"KJK_LEGACY_BLEND_MERGE=1", "KJK_SPIRE_LAYER_GUARD=on"}, {"KJK_LEGACY_BLEND_MERGE=0", "KJK_SPIRE_LAYER_GUARD=off"}} {
		cmd := exec.Cmd{Env: env}
		if err := (Guards{Layers: true}).Attach(&cmd, base, plain); err == nil || len(cmd.Env) != len(env) {
			t.Fatal(env)
		}
	}
	if files, err := os.ReadDir(base); err != nil || len(files) != 0 {
		t.Fatal("created folder for an incompatible pass")
	}
}

func TestAmbientSwitches(t *testing.T) {
	for g, want := range map[Guards]string{
		{Face: true}:                          "a1763208fc2ebe0175b177cec3a0c75d384bdf4ac6f8c9ee448bc28d97c75239",
		{Face: true, Room: true}:              "f1c90c005a63fb96b48b566869de19b6a8f7d17f871675fd690531ee451020ef",
		{Face: true, Metal: true}:             "6147e991c10dc717a48919c0ee5ccf73950534417e95521d9451bbbe28ba7f0f",
		{Face: true, Room: true, Metal: true}: "c2f1e8a615b1400227287a3b8f2eb7df8ca2230010ca6cd2d0330040d89069ad",
		{Room: true}:                          "4e15e22577d258d7f80cc0b10de04bca5d8717ebaedf8f7dd5c79d62d4af36a8",
		{Metal: true}:                         "39528ddd4feabc627e42ee04ce6250210c97770a067a5f5c8836b69d7769c2f0",
		{Room: true, Metal: true}:             "ae240cfa20e1d154360654a0ab8aa3ad5893b8bfec4d132e26fb35d7f46e918d",
	} {
		if got := fmt.Sprintf("%x", sha256.Sum256(g.ambientSource())); got != want {
			t.Errorf("unexpected ambient shader for %+v: %s", g, got)
		}
	}
}

func TestAllGuardsUseOneCheckedFolder(t *testing.T) {
	base := t.TempDir()
	plain := func(os.FileInfo) bool { return false }
	seen := map[string]bool{}
	for i := 0; i < 128; i++ {
		g := Guards{Lightmap: i&1 != 0, Room: i&2 != 0, Water: i&4 != 0, Layers: i&8 != 0, Metal: i&16 != 0, Face: i&32 != 0, Hair: i&64 != 0}
		var cmd exec.Cmd
		if g.Layers {
			cmd.Env = []string{"KJK_LEGACY_BLEND_MERGE=0", "KJK_SPIRE_LAYER_GUARD=on"}
		}
		original := len(cmd.Env)
		if err := g.Attach(&cmd, base, plain); err != nil {
			t.Fatal(err)
		}
		if g == (Guards{}) {
			if len(cmd.Env) != 0 {
				t.Fatal(cmd.Env)
			}
			continue
		}
		if len(cmd.Env) != original+1 {
			t.Fatal(cmd.Env)
		}
		folder := strings.TrimPrefix(cmd.Env[original], "KJK_SHADER_DIR=")
		if seen[folder] {
			t.Fatal("shared folder")
		}
		seen[folder] = true
		for file, required := range map[string]bool{fileName: g.Lightmap, ambientName: g.Room || g.Metal || g.Face || g.Hair, waterName: g.Water, layersName: g.Layers} {
			_, err := os.Stat(filepath.Join(folder, file))
			if required != (err == nil) {
				t.Fatal(g, file, err)
			}
		}
		if g.Room || g.Metal || g.Face || g.Hair || g.Water || g.Layers {
			file := ambientName
			if g.Water {
				file = waterName
			}
			if g.Layers {
				file = layersName
			}
			p := filepath.Join(folder, file)
			if err := os.WriteFile(p, []byte("changed"), 0600); err != nil {
				t.Fatal(err)
			}
			fresh := exec.Cmd{Env: cmd.Env[:original]}
			if err := g.Attach(&fresh, base, plain); err == nil || len(fresh.Env) != original {
				t.Fatal("changed shader accepted")
			}
		}
	}
}

func TestLoadOnlyEmbeddedShader(t *testing.T) {
	base := t.TempDir()
	linked := func(st os.FileInfo) bool { return st.Mode()&os.ModeSymlink != 0 }
	load := func() string {
		var cmd exec.Cmd
		if err := (Guards{Lightmap: true}).Attach(&cmd, base, linked); err != nil {
			t.Fatal(err)
		}
		if len(cmd.Env) != 1 || !strings.HasPrefix(cmd.Env[0], "KJK_SHADER_DIR=") {
			t.Fatal(cmd.Env)
		}
		return strings.TrimPrefix(cmd.Env[0], "KJK_SHADER_DIR=")
	}
	first := load()
	if load() != first || filepath.Dir(first) != base {
		t.Fatal("unstable shader path")
	}
	path := filepath.Join(first, fileName)
	if body, err := os.ReadFile(path); err != nil || !bytes.Equal(body, source) {
		t.Fatal("wrong shader")
	}
	reject := func(check func(os.FileInfo) bool) {
		var cmd exec.Cmd
		if err := (Guards{Lightmap: true}).Attach(&cmd, base, check); err == nil || cmd.Env != nil {
			t.Fatal("adopted unexpected shader")
		}
	}
	reject(func(st os.FileInfo) bool { return st.Name() == fileName })
	reject(func(st os.FileInfo) bool { return st.Name() == filepath.Base(first) })
	other := filepath.Join(first, "ssr.wesl")
	if err := os.WriteFile(other, []byte("foreign"), 0600); err != nil {
		t.Fatal(err)
	}
	reject(linked)
	if err := os.Remove(other); err != nil {
		t.Fatal(err)
	}
	changed := bytes.Clone(source)
	changed[0] ^= 1
	if err := os.WriteFile(path, changed, 0600); err != nil {
		t.Fatal(err)
	}
	reject(linked)
	if body, err := os.ReadFile(path); err != nil || !bytes.Equal(body, changed) {
		t.Fatal("local edits overwritten")
	}
}

func TestHairFill(t *testing.T) {
	// Exact shader tested on Dantooine. The original face, mask and
	// metal settings must be independently switchable.
	g := Guards{Hair: true, Face: true, Masked: true, Metal: true}
	if got := fmt.Sprintf("%x", sha256.Sum256(g.ambientSource())); got != "e2622b075197be38318bc8e4775f7d412c69177e3251521d557a27429a11e63d" {
		t.Fatal(got)
	}
	for i := 0; i < 32; i++ {
		g := Guards{Face: i&1 != 0, Masked: i&2 != 0, Metal: i&4 != 0, Room: i&8 != 0, Hair: i&16 != 0}
		b := g.ambientSource()
		if bytes.Contains(b, []byte("let eyes = ")) != g.Face || bytes.Contains(b, []byte("let weights = spire_weights")) != (g.Masked && g.Face) || bytes.Contains(b, []byte("let strands = (2.8 + 3.2")) != g.Hair {
			t.Fatal("unexpected portrait shader", g)
		}
		if g.Hair && (bytes.Count(b, hair) != 1 || bytes.Count(b, []byte("PROBED, HAS_PBR_RM, PBR_BIT, UNLIT,")) != 1) {
			t.Fatal("missing hair shader or imports", g)
		}
	}
}

func TestMaskedPortraitLift(t *testing.T) {
	if !bytes.Equal((Guards{Masked: true}).ambientSource(), (Guards{}).ambientSource()) {
		t.Fatal("mask lighting without face lighting")
	}
	for _, room := range []bool{false, true} {
		for _, metal := range []bool{false, true} {
			g := Guards{Face: true, Room: room, Metal: metal, Masked: true}
			body := g.ambientSource()
			if bytes.Count(body, []byte("import kjk::odyssey_brdf::{spire_weights};")) != 1 ||
				bytes.Count(body, mask) != 1 || !bytes.Contains(body, []byte("params.ambient.w == 6.0")) {
				t.Fatal("mask composition", g)
			}
		}
	}
	g := Guards{Face: true, Metal: true, Masked: true}
	if got := fmt.Sprintf("%x", sha256.Sum256(g.ambientSource())); got != "364b73adb3443dde33ae44e7bfae2c8dc12e5c1a85a5983789641c72118e5ad2" {
		t.Fatal(got)
	}
}
