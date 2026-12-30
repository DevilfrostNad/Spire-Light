package shading

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestBothGuardsUseOneCheckedFolder(t *testing.T) {
	base := t.TempDir()
	plain := func(os.FileInfo) bool { return false }
	seen := map[string]bool{}
	for _, g := range []Guards{{}, {Room: true}, {Lightmap: true}, {Room: true, Lightmap: true}} {
		var cmd exec.Cmd
		if err := g.Attach(&cmd, base, plain); err != nil {
			t.Fatal(err)
		}
		if g == (Guards{}) {
			if len(cmd.Env) != 0 {
				t.Fatal(cmd.Env)
			}
			continue
		}
		if len(cmd.Env) != 1 {
			t.Fatal(cmd.Env)
		}
		folder := strings.TrimPrefix(cmd.Env[0], "KJK_SHADER_DIR=")
		if seen[folder] {
			t.Fatal("shared folder")
		}
		seen[folder] = true
		for file, required := range map[string]bool{fileName: g.Lightmap, ambientName: g.Room} {
			_, err := os.Stat(filepath.Join(folder, file))
			if required != (err == nil) {
				t.Fatal(g, file, err)
			}
		}
		if g.Room {
			p := filepath.Join(folder, ambientName)
			if err := os.WriteFile(p, []byte("changed"), 0600); err != nil {
				t.Fatal(err)
			}
			var fresh exec.Cmd
			if err := g.Attach(&fresh, base, plain); err == nil || fresh.Env != nil {
				t.Fatal("changed ambient shader accepted")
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
