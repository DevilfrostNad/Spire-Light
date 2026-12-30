package main

import (
	"context"
	"encoding/binary"
	"path/filepath"
	"strings"
	"testing"

	"spirelight/characters"
)

// Header and pixels for importer tests. No game content.
func portraitInputs(t *testing.T) map[string]string {
	t.Helper()
	dir := t.TempDir()
	head := make([]byte, 320)
	binary.LittleEndian.PutUint32(head[4:], 308)
	binary.LittleEndian.PutUint32(head[8:], 4)
	binary.LittleEndian.PutUint32(head[12:], 4273776)
	binary.LittleEndian.PutUint32(head[52:], 196)
	putTest(t, filepath.Join(dir, "N_TraskH.mdl"), string(head))
	putTest(t, filepath.Join(dir, "N_TraskH.mdx"), "test")
	pixel := make([]byte, 21)
	pixel[2], pixel[12], pixel[14], pixel[16] = 2, 1, 1, 24
	for _, name := range []string{"n_repsold01", "n_repsold01_n", "n_repsold01_rm", "n_repsold01_e", "n_repsold01_h"} {
		putTest(t, filepath.Join(dir, name+".tga"), string(pixel))
	}
	return map[string]string{"redrob": dir}
}

func TestPortraitProfilesSurviveRestartAndReset(t *testing.T) {
	setup, o := testInstaller(t)
	record := installTest(t, setup, o)
	s, err := loadSession(setup.root, record)
	testOK(t, err)
	in := portraitInputs(t)
	testOK(t, s.buildModels(in, characters.Options{FacialAnimation: true}, nil))
	s, err = loadSession(setup.root, record)
	testOK(t, err)
	want := portraitPlan{pack: filepath.Join(s.root, localPack), head: true, uniform: true, maps: 4}
	if p := s.portraitPlan(); p != want || p.description() == "" {
		t.Fatalf("incorrect comparison %+v", p)
	}
	host := filepath.Join(s.root, localPack, "models", "n_traskh.toml")
	if !strings.Contains(readTest(t, host), "coarticulation = true") || s.p.ModelFiles["models/n_traskh.toml"] == "" {
		t.Fatal("profile is missing from inventory")
	}
	if !strings.Contains(modelResult(false, true, s.p.ModelFiles), "1") {
		t.Fatal("missing confirmation")
	}
	testOK(t, s.verifyModels())
	testOK(t, s.changeModels(in, nil))
	missingTest(t, host)
	if p := s.portraitPlan(); p != want {
		t.Fatal(p)
	}
	s.p.Characters = false
	if p := s.portraitPlan(); p != (portraitPlan{}) {
		t.Fatal("disabled pack selected", p)
	}
	if _, err := s.comparePortrait(context.Background(), nil); err == nil {
		t.Fatal("identical comparison accepted")
	}
	missingTest(t, filepath.Join(s.root, "User", "Comparisons"))
	testOK(t, s.changeModels(nil, nil))
	missingTest(t, filepath.Join(s.root, localPack))
}

func TestPortraitSourceSelection(t *testing.T) {
	setup, o := testInstaller(t)
	o.Inputs = portraitInputs(t)
	record := installTest(t, setup, o)
	s, err := loadSession(setup.root, record)
	testOK(t, err)
	s.p.Geometry = false
	if p := s.portraitPlan(); p.pack != filepath.Join(s.root, modelDir) || !p.uniform || !p.head || p.maps != 4 {
		t.Fatalf("setup import not found %+v", p)
	}
	s.p.LocalModels = true
	s.p.ModelFiles = map[string]string{"Override/n_repsold_f01.tga": "f", "Override/p_carthh.mdl": "m", "models/n_traskh.toml": "t"}
	if p := s.portraitPlan(); p != (portraitPlan{}) {
		t.Fatal("unrelated inputs selected", p)
	}
	s.p.Geometry = true
	s.base.Enhanced = true
	if p := s.portraitPlan(); p != (portraitPlan{geometry: true}) {
		t.Fatal(p)
	}
	s.base.Enhanced = false
	if s.portraitPlan().geometry {
		t.Fatal("stock KJK cannot smooth models")
	}
}
