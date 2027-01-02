package compare

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"spirelight/mods"
)

func TestCarthHairComparison(t *testing.T) {
	checkStockComparison(t, CarthHair, "p_carthbb", "p_carthh", "p_carthh01", mods.CarthHairMaps)
	// The numbered texture is not valid evidence for the unnumbered mesh.
	checkPlayerEvidence(t, CarthHair, "p_carthh", "p_carthh01")
	checkPlayerOptions(t, CarthHair, "P_CARTHH")
	checkPlayerCancellation(t, CarthHair)
}

func TestCarthHairPage(t *testing.T) {
	cfg := Config{Subject: CarthHair, Portraits: true}
	cfg.Shaders.Face, cfg.Shaders.Masked = true, true
	var other shot
	other.materials.observe([]byte("Spire Light portrait n_traskh/mesh material=hair"))
	page := string(cfg.page(shot{}, other, true))
	for _, want := range []string{"Карт Онаси · Волосы", "рельеф прядей", "карта нормалей", "Включён свет по маскам.",
		`<body data-portrait="carth-hair">`, `<option value="collar">Пряди ×4</option>`, "Лицо ×2", "Показать различия"} {
		if !strings.Contains(page, want) {
			t.Errorf("missing %q", want)
		}
	}
	for _, unwanted := range []string{"радужк", "Траск", "Воротник ×2", "из комплекта персонажей", "{{"} {
		if strings.Contains(page, unwanted) {
			t.Errorf("unexpected %q", unwanted)
		}
	}
	for _, other := range []Config{
		{}, {Subject: Carth}, {Subject: PFHA01}, {Subject: PFHC01}, {Subject: PMHB05},
		{Uniform: MaleUniform}, {Uniform: FemaleUniform},
	} {
		plain := string(other.page(shot{}, shot{}, true))
		if !strings.Contains(plain, `<body data-portrait="">`) || strings.Contains(plain, "Пряди ×4") {
			t.Errorf("hair view leaked into subject %d, uniform %d", other.Subject, other.Uniform)
		}
	}
}

func TestCarthInventory(t *testing.T) {
	const mdl, mdx, tga, tpc = "p_carthh.mdl", "p_carthh.mdx", "p_carthh01.tga", "p_carthh01.tpc"
	for _, tt := range []struct {
		names []string
		valid bool
	}{
		{[]string{mdl, mdx, tga}, true},
		{[]string{"P_CarthH.MDL", mdx, tpc, "P_CarthH01.txi", "n_traskh.mdl"}, true},
		{[]string{mdl, mdx, tga, tpc}, false},
		{[]string{mdl, mdx, tga, "P_CARTHH.MDL"}, false},
		{[]string{mdl, mdx, "p_carthh01_slp.tga", "p_carthh01.txi"}, false},
		{[]string{mdl, mdx, "p_carthh02.tga", "p_carthh.tpc"}, false},
		{[]string{mdl, mdx, "../" + tga}, false},
		{[]string{mdl, tga}, false},
		{[]string{mdx, tga}, false},
	} {
		if CarthAvailable(tt.names) != tt.valid {
			t.Errorf("inventory %v, want %v", tt.names, tt.valid)
		}
	}
}

func TestCarthRun(t *testing.T) {
	for _, mode := range []string{"carth", "carthWrongBody"} {
		t.Run(mode, func(t *testing.T) {
			c := fixture(t, mode)
			c.Subject, c.Geometry, c.Shaders.Face = Carth, false, true
			withPackSource(t, &c, "carth", "P_CarthH.mdl", "P_CarthH.mdx", "P_CarthH01.tga",
				"p_carthbb.mdl", "p_carthbb.mdx", "p_carthh01_slp.tga", "p_carthh01_n.tga",
				"n_traskh.tpc", "p_bastilah.mdl", "appearance.2da", "models/p_carthh.toml")
			path, err := Run(context.Background(), c, nil)
			if mode == "carthWrongBody" {
				if err == nil || !strings.Contains(err.Error(), "сцену") || path != "" {
					t.Fatal("wrong staged actor", path, err)
				}
				return
			}
			if err != nil || !strings.HasPrefix(filepath.Base(filepath.Dir(path)), "Carth-") {
				t.Fatal(path, err)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			page := string(data)
			for _, text := range []string{"Карт Онаси", "P_CarthH01", "Лицо ×2", "1 из 253 440", "Показать различия"} {
				if !strings.Contains(page, text) {
					t.Errorf("missing %q", text)
				}
			}
			for _, text := range []string{"Траск", "JCarter426", "выбрана подсветка лиц", c.Pack, "{{"} {
				if strings.Contains(page, text) {
					t.Errorf("unexpected %q", text)
				}
			}
		})
	}
}

func TestCarthPackValidation(t *testing.T) {
	for _, mode := range []string{"party", "redrob", "unknown", "mixed", "tampered", "incomplete", "ambiguous"} {
		t.Run(mode, func(t *testing.T) {
			c := fixture(t, "pack")
			c.Subject = Carth
			names := []string{"p_carthh.mdl", "p_carthh.mdx", "p_carthh01.tpc", "p_carthh01.txi"}
			source := "party"
			switch mode {
			case "redrob", "unknown":
				source = mode
			case "incomplete":
				names = names[1:]
			case "ambiguous":
				names = append(names, "p_carthh01.tga")
			}
			withPackSource(t, &c, source, names...)
			switch mode {
			case "mixed":
				meta := filepath.Join(c.Pack, "spire-manifest.json")
				data, err := os.ReadFile(meta)
				if err != nil {
					t.Fatal(err)
				}
				// Keep the MDL/MDX pair intact but separate it from the texture source.
				file(t, meta, bytes.Replace(data, []byte(`"source":"party"`), []byte(`"source":"redrob"`), 2))
			case "tampered":
				file(t, filepath.Join(c.Pack, "Override", names[2]), bytes.Repeat([]byte{'x'}, len(names[2])))
			}
			work := t.TempDir()
			ok, err := c.preparePack(context.Background(), work)
			want := mode == "party" || mode == "redrob"
			if ok != want || (err == nil) != want {
				t.Fatal(ok, err)
			}
			if ok {
				for _, name := range names {
					data, err := os.ReadFile(filepath.Join(work, "assets", "Override", name))
					if err != nil || string(data) != name {
						t.Error(name, err)
					}
				}
			}
		})
	}
}

func TestCarthIncompatibleOptions(t *testing.T) {
	for _, c := range []Config{
		{Subject: Subject(255)}, {Subject: Carth},
		{Subject: Carth, Pack: "pack", Uniform: MaleUniform},
		{Subject: Carth, Pack: "pack", Geometry: true},
		{Subject: Carth, Pack: "pack", People: true},
		{Subject: Carth, Pack: "pack", Portraits: true},
	} {
		if path, err := Run(context.Background(), c, nil); path != "" || err == nil ||
			(!strings.Contains(err.Error(), "персонаж") && !strings.Contains(err.Error(), "Карта")) {
			t.Fatal("expected selection error", c, path, err)
		}
	}
}
