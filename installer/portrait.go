package main

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"spirelight/compare"
	"spirelight/mods"
)

type portraitPlan struct {
	pack                                             string
	head, uniform, geometry, people, materials, mask bool
	maps                                             int
}

func (s session) enhancedLight() bool {
	mode := s.settings["display.lighting"]
	return mode == "enhanced" || mode == "baked"
}

func (s session) canUsePortraits() bool {
	return s.base.Enhanced && s.enhancedLight() && s.settings["display.pbr"] == "true"
}

// Only an explicit user action can enable the dependencies. Keep a working
// Enhanced Lightmaps installation and the user's other display choices.
func (s *session) setPortraits(enable bool) {
	s.p.Portraits = enable && s.base.Enhanced
	if s.p.Portraits && !s.canUsePortraits() {
		s.settings["display.pbr"] = "true"
		if !s.enhancedLight() {
			s.settings["display.lighting"] = "enhanced"
		}
		s.settings["display.preset"] = "custom"
	}
}

func (s *session) setPBR(enable bool) {
	if !enable {
		s.p.Portraits = false
	}
	s.settings["display.pbr"] = fmt.Sprint(enable)
	s.settings["display.preset"] = "custom"
}

func (p portraitPlan) available() bool {
	return p.pack != "" || p.geometry || p.people || p.materials
}

// Use the inventory already recorded by the launcher. No user files are
// scanned on the UI thread. Run checks the selected resources before use.
func (s session) portraitPlan() portraitPlan {
	i := s.effective()
	p := portraitPlan{geometry: i.Geometry, people: i.detail.People, materials: i.portraits}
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
		name = strings.ToLower(name)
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
		case "n_traskh_slp":
			p.mask = true
			p.maps++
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
	switch {
	case p.head && p.uniform:
		parts = append(parts, "голова и форма Траска")
	case p.head:
		parts = append(parts, "голова Траска")
	case p.uniform:
		parts = append(parts, "форма Республики")
	}
	if p.people {
		parts = append(parts, "«Персонажи и одежда»")
	} else if p.geometry {
		parts = append(parts, "сглаживание")
	}
	if p.materials {
		parts = append(parts, "материалы")
	}
	if len(parts) == 0 {
		return "Выберите модели или включите эффекты в разделе «Графика»."
	}
	return "После   ·   " + strings.Join(parts, " + ")
}

const uniformID = "sl-jc-uniform"

func (s session) comparePortrait(ctx context.Context, progress func(int, string)) (string, error) {
	return s.runPortrait(ctx, compare.NoUniform, progress)
}

func (s session) runPortrait(ctx context.Context, uniform compare.Uniform, progress func(int, string)) (string, error) {
	if err := s.ready(); err != nil {
		return "", err
	}
	var p portraitPlan
	if uniform != compare.NoUniform {
		path, err := mods.VerifiedCatalogPath(s.root, uniformID)
		if err != nil {
			return "", err
		}
		p = portraitPlan{pack: path, uniform: true}
	} else {
		p = s.portraitPlan()
	}
	if !p.available() {
		return "", fmt.Errorf("Выберите голову Траска или форму Республики. В разделе «Графика» можно включить «Персонажи и одежда», сглаживание или «Кожа, глаза и волосы».")
	}
	if err := trusted(s.root, s.base); err != nil {
		return "", err
	}
	// Always use the main installation, even while K1R or Russian is selected.
	// Never prepare or persist a play session merely to render a comparison.
	defer s.afterPlayer()
	return compare.Run(ctx, compare.Config{
		Root: s.root, Exe: filepath.Join(s.root, playerPath),
		K1: s.base.K1, K2: s.base.K2, Pack: p.pack, Uniform: uniform, Geometry: p.geometry,
		Settings: s.settings, Portraits: p.materials, People: p.people,
		MergeTransparency: s.p.MergeTransparency, GuardTransparency: s.layerGuard(), Edges: s.edgeFilters(), Motion: s.motionOptions(),
		LightmapGuard: s.p.LightmapGuard, RoomGuard: s.p.RoomGuard,
	}, progress)
}

func modelResult(reset, motion bool, files map[string]string) string {
	if reset {
		return "Локальный набор удалён"
	}
	// Only count files that survived source priority and were actually
	// installed, including the case where a browser renamed the download.
	var profiles, masks int
	for name := range files {
		if strings.HasPrefix(name, "models/") && strings.HasSuffix(name, ".toml") {
			profiles++
		}
		if strings.HasPrefix(name, "Override/") && strings.HasSuffix(name, "_slp.tga") {
			masks++
		}
	}
	summary := fmt.Sprintf("Набор подключён. Масок — %d.", masks)
	if !motion {
		return summary
	}
	return fmt.Sprintf("%s Профилей мимики — %d.", summary, profiles)
}
