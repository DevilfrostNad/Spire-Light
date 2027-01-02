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

func TestWhitecapsWaterVariants(t *testing.T) {
	base := t.TempDir()
	plain := func(os.FileInfo) bool { return false }
	seen := map[string]bool{}
	for g, want := range map[Guards]string{
		{FullDepth: true}:                               "",
		{Water: true, FullDepth: true}:                  "fb7a40aae5b047bfe404bae43eb9b53c79c149d464278d23fcf4b835af10f4ab",
		{Whitecaps: true, FullDepth: true}:              "0b46df57c2e600630ca24d363565f90d867c36270f83450a8affd3e036f927ef",
		{Water: true, Whitecaps: true, FullDepth: true}: "2af14206cb6bb3aa234dc1d5a3aad6b87bccf27c838a6474239b341c40ca15a7",
	} {
		var cmd exec.Cmd
		if err := g.Attach(&cmd, base, plain); err != nil {
			t.Fatal(err)
		}
		if want == "" {
			if len(cmd.Env) != 0 {
				t.Fatal("water override without a selected effect", cmd.Env)
			}
			continue
		}
		if len(cmd.Env) == 0 || !strings.HasPrefix(cmd.Env[0], "KJK_SHADER_DIR=") {
			t.Fatal(cmd.Env)
		}
		dir := strings.TrimPrefix(cmd.Env[0], "KJK_SHADER_DIR=")
		if seen[dir] || slices.Contains(cmd.Env, "KJK_DEPTH_PREPASS=full") != g.Water {
			t.Fatal("shared folder or incorrect prepass", g, cmd.Env)
		}
		seen[dir] = true
		body, err := os.ReadFile(filepath.Join(dir, waterName))
		if err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprintf("%x", sha256.Sum256(body)); got != want {
			t.Fatalf("unexpected water shader for %+v: %s", g, got)
		}
		if !g.Whitecaps {
			continue
		}
		if bytes.Count(body, whitecaps) != 1 {
			t.Fatal("expected exactly one whitecaps fragment")
		}
		rest := bytes.Replace(body, whitecaps, nil, 1)
		if g.Water {
			if !bytes.Equal(rest, water) {
				t.Fatal("changed the guarded water shader outside the whitecaps fragment")
			}
		} else if got := fmt.Sprintf("%x", sha256.Sum256(rest)); got != "211ecfa65e294b18630b0e1cc5e6285eeea1f7a8adf53a9b2e6da458b338be59" {
			t.Fatal("expected KJK water with the MIT notice and stock refraction", got)
		}
	}
}

func TestWhitecapsFolderIsolation(t *testing.T) {
	base := t.TempDir()
	plain := func(os.FileInfo) bool { return false }
	attach := func(g Guards) string {
		t.Helper()
		var cmd exec.Cmd
		if err := g.Attach(&cmd, base, plain); err != nil {
			t.Fatal(err)
		}
		if len(cmd.Env) != 1 {
			t.Fatal(cmd.Env)
		}
		return strings.TrimPrefix(cmd.Env[0], "KJK_SHADER_DIR=")
	}
	g := Guards{Water: true, Lightmap: true}
	before := attach(g)
	g.Whitecaps = true
	after := attach(g)
	if before == after || attach(g) != after {
		t.Fatal("water variants share a folder or cannot reuse it")
	}
	path := filepath.Join(after, waterName)
	if err := os.WriteFile(path, []byte("edited"), 0600); err != nil {
		t.Fatal(err)
	}
	var retry exec.Cmd
	if err := g.Attach(&retry, base, plain); err == nil || retry.Env != nil {
		t.Fatal("accepted a modified shader")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "edited" {
		t.Fatal("overwrote a modified shader")
	}
	g.Whitecaps = false
	if attach(g) != before || !matches(before, []shader{{fileName, source}, {waterName, water}}, plain) {
		t.Fatal("disabling whitecaps changed the original folder")
	}
}
