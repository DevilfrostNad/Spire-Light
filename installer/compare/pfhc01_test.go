package compare

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"spirelight/mods"
)

func TestPFHC01Comparison(t *testing.T) {
	cfg := fixture(t, "pack")
	cfg.Subject, cfg.Portraits = PFHC01, true
	cfg.Shaders.Face, cfg.Shaders.Hair, cfg.Shaders.Masked = true, true, true
	if body, head := cfg.portraitModels(); body != "pfbal" || head != "pfhc01" {
		t.Fatal(body, head)
	}
	if cfg.sceneShaders(false) != cfg.Shaders || cfg.sceneShaders(true) != cfg.Shaders {
		t.Fatal("both captures must retain the selected shaders")
	}
	for _, after := range []bool{false, true} {
		work := t.TempDir()
		env := cfg.environment(work, after)
		for _, setting := range []string{"KJK_SPIRE_PORTRAITS=on", "KJK_SPIRE_MODELS=off", "KJK_SPIRE_DETAIL=off"} {
			if !slices.Contains(env, setting) {
				t.Fatalf("after=%v, missing %s", after, setting)
			}
		}
		want := profile
		pack := false
		if after {
			var err error
			pack, err = cfg.preparePack(context.Background(), work)
			if err != nil || !pack {
				t.Fatal(pack, err)
			}
			want += layer
			mask, normals := mods.PFHC01Maps()
			dir := filepath.Join(work, "assets", "Override")
			files, err := os.ReadDir(dir)
			if err != nil || len(files) != 2 {
				t.Fatal(files, err)
			}
			for name, expected := range map[string][]byte{"pfhc01_slp.tga": mask, "pfhc01_n.tga": normals} {
				data, err := os.ReadFile(filepath.Join(dir, name))
				if err != nil || !bytes.Equal(data, expected) {
					t.Fatal(name, err)
				}
			}
		}
		// Stop immediately after the exclusive profile write, before any
		// process starts. Neither capture may use the active game profile.
		file(t, filepath.Join(work, "settings.json"), []byte("existing"))
		if _, _, err := cfg.runScene(context.Background(), work, nil, pack, after); !errors.Is(err, os.ErrExist) {
			t.Fatal("expected settings collision", err)
		}
		data, err := os.ReadFile(filepath.Join(work, "profile.toml"))
		if err != nil || string(data) != want || strings.Count(want, "enabled = false") != 2 {
			t.Fatalf("after=%v, unexpected profile %s, %v", after, data, err)
		}
		if !after {
			if _, err := os.Lstat(filepath.Join(work, "assets")); !os.IsNotExist(err) {
				t.Fatal("baseline contains staged assets", err)
			}
		}
	}
}

func TestPFHC01MaterialEvidence(t *testing.T) {
	const skin = "Spire Light portrait PFHC01/head material=skin"
	const mask = "Spire Light portrait pfhc01/HEAD material=mask"
	const left = "Spire Light portrait pfhc01/eyela material=eyes"
	const right = "Spire Light portrait PFHC01/EyeRA material=eyes"
	for _, sample := range []struct {
		head, eye     string
		before, after bool
	}{
		{skin, left, true, false},
		{mask, right, false, true},
		{skin + "\n" + mask, left, false, false},
		{mask, "", false, false},
		{skin, "Spire Light portrait n_traskh/eyela material=eyes", false, false},
		{"Spire Light portrait pfhc01d1/head material=mask", right, false, false},
		{"Spire Light portrait pfhc01/eyera material=mask", left, false, false},
	} {
		logs := [][]byte{[]byte(sample.head), []byte(sample.eye)}
		if pfhc01Observed(logs, false) != sample.before || pfhc01Observed(logs, true) != sample.after {
			t.Errorf("incorrect material evidence for %+v", sample)
		}
	}
}

func TestPFHC01Page(t *testing.T) {
	cfg := Config{Subject: PFHC01, Portraits: true}
	cfg.Shaders.Face, cfg.Shaders.Hair = true, true
	var other shot
	// Other actors may have material records in the same scene.
	other.materials.observe([]byte("Spire Light portrait n_traskh/mesh material=hair\nSpire Light portrait n_repsold/body material=cloth"))
	for _, after := range []shot{{}, other} {
		page := string(cfg.page(shot{}, after, true))
		for _, label := range []string{"Героиня PFHC01", "Показать различия"} {
			if !strings.Contains(page, label) {
				t.Errorf("missing %q", label)
			}
		}
		for _, label := range []string{"Траск", "N_TraskH", "N_RepSold", "JCarter426", "Карт Онаси", "{{"} {
			if strings.Contains(page, label) {
				t.Errorf("unexpected %q", label)
			}
		}
	}
}

func TestPFHC01InvalidOptions(t *testing.T) {
	for _, cfg := range []Config{
		{Subject: PFHC01},
		{Subject: PFHC01, Portraits: true, Pack: "external"},
		{Subject: PFHC01, Portraits: true, Geometry: true},
		{Subject: PFHC01, Portraits: true, People: true},
		{Subject: PFHC01, Portraits: true, Uniform: MaleUniform},
		{Subject: PFHC01, Portraits: true, Uniform: FemaleUniform},
	} {
		if path, err := Run(context.Background(), cfg, nil); path != "" || err == nil || !strings.Contains(err.Error(), "PFHC01") {
			t.Fatal("expected PFHC01 selection error", cfg, path, err)
		}
	}
}

func TestPFHC01Cancellation(t *testing.T) {
	cfg := Config{Subject: PFHC01, Portraits: true}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	work := t.TempDir()
	if pack, err := cfg.preparePack(ctx, work); pack || !errors.Is(err, context.Canceled) {
		t.Fatal(pack, err)
	}
	if path, err := Run(ctx, cfg, nil); path != "" || !errors.Is(err, context.Canceled) {
		t.Fatal(path, err)
	}
	if _, err := os.Stat(filepath.Join(work, "assets", "Override", "pfhc01_slp.tga")); !os.IsNotExist(err) {
		t.Fatal("canceled comparison wrote a mask", err)
	}
}
