package main

import (
	"os"
	"path/filepath"
	"testing"
)

// The smoke test is opt-in. It uses only an already verified embedded player,
// fake game directory entries and a throwaway profile. No game is launched.
func TestPackagedPlayer(t *testing.T) {
	if os.Getenv("SPIRE_PACKAGED_TEST") != "1" {
		t.Skip("requires prepared installer assets")
	}
	s, o := testInstaller(t)
	p, err := bundled()
	testOK(t, err)
	s.data = p
	s.inspect = validateProfile
	s.report = func(percent int, text string) { t.Log(percent, text) }
	installTest(t, s, o)
	putTest(t, filepath.Join(s.root, "User/saves/slot/test.sav"), "retained")
	o.Preset = "lite"
	src := filepath.Join(filepath.Dir(s.root), "test characters")
	// Original 1x1 BGR TGA for the integration test.
	b := make([]byte, 21)
	b[2] = 2
	b[12] = 1
	b[14] = 1
	b[16] = 24
	putTest(t, filepath.Join(src, "pmha01.tga"), string(b))
	o.Inputs = map[string]string{"redrob": src}
	changed := installTest(t, s, o)
	if !changed.Models || changed.layers()[0] != "spire-light-lite" {
		t.Fatal("missing updated content")
	}
	if err := validateProfile(s.root, changed); err != nil {
		t.Fatal(err)
	}
	testOK(t, s.uninstall())
	if readTest(t, filepath.Join(s.root, "User/saves/slot/test.sav")) != "retained" {
		t.Fatal("save changed")
	}
}
