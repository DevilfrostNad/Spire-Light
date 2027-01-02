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
	checkPlayerComparison(t, PFHC01, "pfbal", "pfhc01", mods.PFHC01Maps)
}

func TestPMHB05Comparison(t *testing.T) {
	checkPlayerComparison(t, PMHB05, "pmbbl", "pmhb05", mods.PMHB05Maps)
}

func TestPFHA01Comparison(t *testing.T) {
	checkPlayerComparison(t, PFHA01, "pfbal", "pfha01", mods.PFHA01Maps)
}

func checkPlayerComparison(t *testing.T, subject Subject, body, head string, maps func() ([]byte, []byte)) {
	t.Helper()
	checkStockComparison(t, subject, body, head, head, maps)
}

func checkStockComparison(t *testing.T, subject Subject, body, head, texture string, maps func() ([]byte, []byte)) {
	t.Helper()
	cfg := fixture(t, "pack")
	cfg.Subject, cfg.Portraits = subject, true
	cfg.Shaders.Face, cfg.Shaders.Hair, cfg.Shaders.Masked = true, true, true
	if b, h := cfg.portraitModels(); b != body || h != head {
		t.Fatal(b, h)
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
	}
	work := t.TempDir()
	pack, err := cfg.preparePack(context.Background(), work)
	if err != nil || !pack {
		t.Fatal(pack, err)
	}
	mask, normals := maps()
	dir := filepath.Join(work, "assets", "Override")
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 2 {
		t.Fatal(files, err)
	}
	for name, expected := range map[string][]byte{texture + "_slp.tga": mask, texture + "_n.tga": normals} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || !bytes.Equal(data, expected) {
			t.Fatal(name, err)
		}
	}
}

func TestPFHC01MaterialEvidence(t *testing.T) {
	checkPlayerEvidence(t, PFHC01, "pfhc01", "pmhb05")
}

func TestPMHB05MaterialEvidence(t *testing.T) {
	checkPlayerEvidence(t, PMHB05, "pmhb05", "pfhc01")
}

func TestPFHA01MaterialEvidence(t *testing.T) {
	checkPlayerEvidence(t, PFHA01, "pfha01", "pfhc01")
}

func checkPlayerEvidence(t *testing.T, subject Subject, head, other string) {
	t.Helper()
	player, ok := subject.playerHead()
	if !ok {
		t.Fatal(subject)
	}
	skin := "Spire Light portrait " + strings.ToUpper(head) + "/head material=skin"
	mask := "Spire Light portrait " + head + "/HEAD material=mask"
	left := "Spire Light portrait " + head + "/eyela material=eyes"
	right := "Spire Light portrait " + strings.ToUpper(head) + "/EyeRA material=eyes"
	for _, sample := range []struct {
		head, eye     string
		before, after bool
	}{
		{skin, left, true, false},
		{mask, right, false, true},
		{skin + "\n" + mask, left, false, false},
		{mask, "", false, false},
		{skin, "Spire Light portrait n_traskh/eyela material=eyes", false, false},
		{"Spire Light portrait " + head + "d1/head material=mask", right, false, false},
		{"Spire Light portrait " + head + "/eyera material=mask", left, false, false},
		{"Spire Light portrait " + other + "/head material=skin", right, false, false},
		{"Spire Light portrait " + other + "/head material=mask", left, false, false},
		{mask, "Spire Light portrait " + other + "/eyera material=eyes", false, false},
		{mask + "\nSpire Light portrait " + other + "/head material=skin", right, false, true},
	} {
		logs := [][]byte{[]byte(sample.head), []byte(sample.eye)}
		if player.observed(logs, false) != sample.before || player.observed(logs, true) != sample.after {
			t.Errorf("incorrect material evidence for %+v", sample)
		}
	}
}

func TestPFHC01Page(t *testing.T) {
	checkPlayerPage(t, PFHC01, "Героиня PFHC01", "PMHB05")
}

func TestPMHB05Page(t *testing.T) {
	checkPlayerPage(t, PMHB05, "Герой PMHB05", "PFHC01")
}

func TestPFHA01Page(t *testing.T) {
	checkPlayerPage(t, PFHA01, "Героиня PFHA01", "PFHC01")
}

func checkPlayerPage(t *testing.T, subject Subject, title, otherHead string) {
	t.Helper()
	cfg := Config{Subject: subject, Portraits: true}
	cfg.Shaders.Face, cfg.Shaders.Hair = true, true
	var other shot
	// Other actors may have material records in the same scene.
	other.materials.observe([]byte("Spire Light portrait n_traskh/mesh material=hair\nSpire Light portrait n_repsold/body material=cloth"))
	for _, after := range []shot{{}, other} {
		page := string(cfg.page(shot{}, after, true))
		for _, label := range []string{title, "Показать различия"} {
			if !strings.Contains(page, label) {
				t.Errorf("missing %q", label)
			}
		}
		for _, label := range []string{otherHead, "Траск", "N_TraskH", "N_RepSold", "JCarter426", "Карт Онаси", "{{"} {
			if strings.Contains(page, label) {
				t.Errorf("unexpected %q", label)
			}
		}
	}
}

func TestPFHC01InvalidOptions(t *testing.T) {
	checkPlayerOptions(t, PFHC01, "PFHC01")
}

func TestPMHB05InvalidOptions(t *testing.T) {
	checkPlayerOptions(t, PMHB05, "PMHB05")
}

func TestPFHA01InvalidOptions(t *testing.T) {
	checkPlayerOptions(t, PFHA01, "PFHA01")
}

func checkPlayerOptions(t *testing.T, subject Subject, code string) {
	t.Helper()
	for _, cfg := range []Config{
		{Subject: subject},
		{Subject: subject, Portraits: true, Pack: "external"},
		{Subject: subject, Portraits: true, Geometry: true},
		{Subject: subject, Portraits: true, People: true},
		{Subject: subject, Portraits: true, Uniform: MaleUniform},
		{Subject: subject, Portraits: true, Uniform: FemaleUniform},
	} {
		if path, err := Run(context.Background(), cfg, nil); path != "" || err == nil || !strings.Contains(err.Error(), code) {
			t.Fatal("expected player selection error", cfg, path, err)
		}
	}
}

func TestPFHC01Cancellation(t *testing.T) {
	checkPlayerCancellation(t, PFHC01)
}

func TestPMHB05Cancellation(t *testing.T) {
	checkPlayerCancellation(t, PMHB05)
}

func TestPFHA01Cancellation(t *testing.T) {
	checkPlayerCancellation(t, PFHA01)
}

func checkPlayerCancellation(t *testing.T, subject Subject) {
	t.Helper()
	cfg := Config{Subject: subject, Portraits: true}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	work := t.TempDir()
	if pack, err := cfg.preparePack(ctx, work); pack || !errors.Is(err, context.Canceled) {
		t.Fatal(pack, err)
	}
	if path, err := Run(ctx, cfg, nil); path != "" || !errors.Is(err, context.Canceled) {
		t.Fatal(path, err)
	}
	if _, err := os.Stat(filepath.Join(work, "assets")); !os.IsNotExist(err) {
		t.Fatal("canceled comparison staged assets", err)
	}
}

func TestPlayerPortraitRun(t *testing.T) {
	for _, sample := range []struct {
		subject             Subject
		mode, code, failure string
	}{
		{PFHC01, "pfhc01", "PFHC01", ""},
		{PMHB05, "pmhb05", "PMHB05", ""},
		{PFHA01, "pfha01", "PFHA01", ""},
		{CarthHair, "carthHair", "CarthHair", ""},
		{CarthHair, "carthHairOtherMask", "CarthHair", "материалы головы и глаз P_CARTHH"},
		{CarthHair, "carthHairOtherEyes", "CarthHair", "материалы головы и глаз P_CARTHH"},
		{CarthHair, "carthHairWrongBody", "CarthHair", "сцену"},
		{PFHA01, "pfha01OtherMask", "PFHA01", "материалы головы и глаз PFHA01"},
		{PFHA01, "pfha01OtherEyes", "PFHA01", "материалы головы и глаз PFHA01"},
		{PFHA01, "pfha01WrongBody", "PFHA01", "сцену"},
		{PMHB05, "pmhb05OtherMask", "PMHB05", "материалы головы и глаз PMHB05"},
		{PFHC01, "pfhc01OtherEyes", "PFHC01", "материалы головы и глаз PFHC01"},
		{PMHB05, "pmhb05WrongBody", "PMHB05", "сцену"},
	} {
		t.Run(sample.mode, func(t *testing.T) {
			cfg := fixture(t, sample.mode)
			cfg.Subject, cfg.Geometry, cfg.Portraits, cfg.Shaders.Face = sample.subject, false, true, true
			path, err := Run(context.Background(), cfg, nil)
			if sample.failure != "" {
				if err == nil || !strings.Contains(err.Error(), sample.failure) || path != "" {
					t.Fatal("expected", sample.failure, path, err)
				}
				return
			}
			if err != nil || !strings.HasPrefix(filepath.Base(filepath.Dir(path)), sample.code+"-") {
				t.Fatal(path, err)
			}
			page, err := os.ReadFile(path)
			label := sample.code
			if sample.subject == CarthHair {
				label = "Карт Онаси · Волосы"
			}
			if err != nil || !bytes.Contains(page, []byte(label)) || bytes.Count(page, []byte("data:image/png;base64,")) != 2 {
				t.Fatal("incomplete player comparison", err)
			}
		})
	}
}
