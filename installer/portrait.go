package main

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"spirelight/compare"
)

type portraitPlan struct {
	pack                    string
	head, uniform, geometry bool
	maps                    int
}

// Use the inventory already recorded by the launcher. No user files are
// scanned on the UI thread. Run checks the selected resources before use.
func (s session) portraitPlan() portraitPlan {
	p := portraitPlan{geometry: s.base.Enhanced && s.p.Geometry}
	if !s.p.Characters || !(s.base.Models || s.p.LocalModels) {
		return p
	}
	base := modelDir
	prefix := strings.TrimPrefix(base, "App/") + "/Override/"
	files := s.base.Files
	if s.p.LocalModels {
		base = localPack
		prefix = "Override/"
		files = s.p.ModelFiles
	}
	for rel := range files {
		name, ok := strings.CutPrefix(rel, prefix)
		if !ok || !compare.IsPortraitAsset(name) {
			continue
		}
		ext := filepath.Ext(name)
		if ext == ".txi" || ext == ".mdx" {
			continue
		}
		stem := strings.TrimSuffix(name, ext)
		switch stem {
		case "n_traskh", "n_traskh01":
			p.head = true
		case "n_repsold", "n_repsold01":
			p.uniform = true
		default:
			if strings.HasSuffix(stem, "_n") || strings.HasSuffix(stem, "_rm") || strings.HasSuffix(stem, "_e") || strings.HasSuffix(stem, "_h") {
				p.maps++
			}
		}
	}
	if p.head || p.uniform {
		p.pack = filepath.Join(s.root, base)
	}
	return p
}

func (p portraitPlan) description() string {
	var parts []string
	if p.head {
		parts = append(parts, "голова Траска")
	}
	if p.uniform {
		parts = append(parts, "форма Республики")
	}
	if p.geometry {
		parts = append(parts, "сглаживание")
	}
	if len(parts) == 0 {
		return "Выберите модели или включите сглаживание в разделе «Графика»."
	}
	return "После   ·   " + strings.Join(parts, "  +  ")
}

func (s session) comparePortrait(ctx context.Context, progress func(int, string)) (string, error) {
	if err := s.ready(); err != nil {
		return "", err
	}
	p := s.portraitPlan()
	if p.pack == "" && !p.geometry {
		return "", fmt.Errorf("Для сравнения нужна замена головы Траска, формы N_RepSold или сглаживание моделей.")
	}
	if err := trusted(s.root, s.base); err != nil {
		return "", err
	}
	// Always use the main installation, even while K1R or Russian is selected.
	// Never prepare or persist a play session merely to render a comparison.
	return compare.Run(ctx, compare.Config{
		Root: s.root, Exe: filepath.Join(s.root, playerPath),
		K1: s.base.K1, K2: s.base.K2, Pack: p.pack, Geometry: p.geometry,
		Settings: s.settings,
	}, progress)
}

func modelResult(reset, motion bool, files map[string]string) string {
	if reset {
		return "Локальный набор удалён"
	}
	if !motion {
		return "Модели подключены. Сглаживание отключено."
	}
	var count int
	for name := range files {
		if strings.HasPrefix(name, "models/") && strings.HasSuffix(name, ".toml") {
			count++
		}
	}
	if count == 0 {
		return "Набор подключён. Подходящих голов для мимики нет."
	}
	return fmt.Sprintf("Модели подключены. Профилей мимики — %d.", count)
}
