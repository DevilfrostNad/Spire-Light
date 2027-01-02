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

func TestImportedLighting(t *testing.T) {
	license, err := os.ReadFile("lighting.LICENSE.txt")
	if err != nil {
		t.Fatal(err)
	}
	body, err := flashSource()
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range []struct {
		name string
		body []byte
		sha  string
	}{
		{lightingName, lighting, "f415321c20b70ecf1bcab2cf725bb207fdf6155673fbaa8fab4ab08d7d2ec4c7"},
		{"KJK notice", license, "3633dfddde00eb62563c9747ba995b0f4e7fa68c594ab3644e78ec1ad0ea24b3"},
		{"soften.inc.wesl", soften, "23243897b2e4cf852c38fc9702e124de9d328ba944ba84092a1964ce865bd8ec"},
		{"soft", body, "01c34da7360c3548f219d90fcd1fab206437f0784d947ba38818909f2340c9a1"},
	} {
		if got := fmt.Sprintf("%x", sha256.Sum256(file.body)); got != file.sha {
			t.Errorf("%s changed: %s", file.name, got)
		}
	}
	original, ok := bytes.CutSuffix(body, append([]byte{'\n'}, soften...))
	if !ok || !bytes.Equal(bytes.Replace(original, []byte("+ spire_soft_flash(accum, trans),"), []byte("+ accum,"), 1), lighting) {
		t.Fatal("unrelated KJK shader changes")
	}
}

func TestFlashSelection(t *testing.T) {
	base := t.TempDir()
	plain := func(os.FileInfo) bool { return false }
	attach := func(g Guards, guard string) string {
		t.Helper()
		env := []string{"KJK_LEGACY_BLEND_MERGE=0", "KJK_SPIRE_LAYER_GUARD=" + guard}
		cmd := exec.Cmd{Env: slices.Clone(env)}
		if err := g.Attach(&cmd, base, plain); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(cmd.Env[:len(env)], env) {
			t.Fatal("changed the layer settings")
		}
		if len(cmd.Env) == len(env) {
			return ""
		}
		if len(cmd.Env) != len(env)+1 || !strings.HasPrefix(cmd.Env[len(env)], "KJK_SHADER_DIR=") {
			t.Fatal(cmd.Env)
		}
		return strings.TrimPrefix(cmd.Env[len(env)], "KJK_SHADER_DIR=")
	}
	if attach(Guards{}, "off") != "" {
		t.Fatal("enabled a shader by default")
	}
	body, err := flashSource()
	if err != nil {
		t.Fatal(err)
	}
	if !matches(attach(Guards{Flashes: true}, "off"), []shader{{lightingName, body}}, plain) {
		t.Fatal("standalone flashes selected another shader")
	}
	g := Guards{Layers: true, Lightmap: true}
	before := attach(g, "on")
	original := []shader{{fileName, source}, {layersName, layers}}
	g.Flashes = true
	after := attach(g, "on")
	if after == before || !matches(after, append(original, shader{lightingName, body}), plain) {
		t.Fatal("incorrect combined folder")
	}
	g.Flashes = false
	if attach(g, "on") != before || !matches(before, original, plain) {
		t.Fatal("disabling flashes changed the original folder")
	}
}

func TestFlashGuardsAndEdits(t *testing.T) {
	base := t.TempDir()
	plain := func(os.FileInfo) bool { return false }
	g := Guards{Flashes: true, Layers: true}
	for _, env := range [][]string{
		{"KJK_LEGACY_BLEND_MERGE=0", "KJK_SPIRE_LAYER_GUARD=off"},
		{"KJK_LEGACY_BLEND_MERGE=1", "KJK_SPIRE_LAYER_GUARD=on"},
	} {
		cmd := exec.Cmd{Env: slices.Clone(env)}
		if err := g.Attach(&cmd, base, plain); err == nil || !slices.Equal(cmd.Env, env) {
			t.Fatal("bypassed the strict layer guard")
		}
	}
	g.Layers = false
	var cmd exec.Cmd
	if err := g.Attach(&cmd, base, plain); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(strings.TrimPrefix(cmd.Env[0], "KJK_SHADER_DIR="), lightingName)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	data[0] ^= 1
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	var retry exec.Cmd
	if err := g.Attach(&retry, base, plain); err == nil || retry.Env != nil {
		t.Fatal("accepted a changed shader")
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, data) {
		t.Fatal("overwrote a changed shader")
	}
}
