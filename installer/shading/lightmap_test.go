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

func TestAllGuardsUseOneCheckedFolder(t *testing.T) {
	base := t.TempDir()
	plain := func(os.FileInfo) bool { return false }
	seen := map[string]bool{}
	for i := 0; i < 8; i++ {
		g := Guards{Lightmap: i&1 != 0, Room: i&2 != 0, Water: i&4 != 0}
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
		for file, required := range map[string]bool{fileName: g.Lightmap, ambientName: g.Room, waterName: g.Water} {
			_, err := os.Stat(filepath.Join(folder, file))
			if required != (err == nil) {
				t.Fatal(g, file, err)
			}
		}
		if g.Room || g.Water {
			file := ambientName
			if g.Water {
				file = waterName
			}
			p := filepath.Join(folder, file)
			if err := os.WriteFile(p, []byte("changed"), 0600); err != nil {
				t.Fatal(err)
			}
			var fresh exec.Cmd
			if err := g.Attach(&fresh, base, plain); err == nil || fresh.Env != nil {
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
