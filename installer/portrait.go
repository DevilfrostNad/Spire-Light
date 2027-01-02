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

// The menu uses the active inventory only. Revalidate the pack on the
// worker before the comparison, just as for launching a play session.
func (s session) portraitSource() (dir, prefix string, files map[string]string) {
	if !s.p.Characters {
		return "", "", nil
	}
	if s.p.LocalModels {
		return filepath.Join(s.root, localPack), "Override/", s.p.ModelFiles
	}
	if s.base.Models {
		return filepath.Join(s.root, modelDir), strings.TrimPrefix(modelDir, "App/") + "/Override/", s.base.Files
	}
	return "", "", nil
}

// Each mask fits only the original K1 head's UV layout. Skip it for an
// external Override or when the character pack replaces that head.
// Separate addons are checked from their verified directories by mods.
func (s session) allowStockCarth() bool {
	return s.effective().portraits && s.stockModelAvailable(mods.ReplacesCarthHead)
}

func (s session) allowStockTrask() bool {
	return s.effective().portraits && s.stockModelAvailable(mods.ReplacesTraskHead)
}

// Keep all alignment variants together, including the return to neutral.
func (s session) allowStockPFHC01() bool {
	return s.effective().portraits && s.stockModelAvailable(mods.ReplacesPFHC01)
}

func (s session) allowStockPMHB05() bool {
	return s.effective().portraits && s.stockModelAvailable(mods.ReplacesPMHB05)
}

func (s session) allowStockPFHA01() bool {
	return s.effective().portraits && s.stockModelAvailable(mods.ReplacesPFHA01)
}

// The uniform has a real roughness map, independent of the face presets.
func (s session) allowStockUniform() bool {
	return s.canUsePortraits() && s.stockModelAvailable(mods.ReplacesRepublicUniform)
}

func (s session) allowStockArmor() bool {
	return s.canUsePortraits() && s.stockModelAvailable(mods.ReplacesSithArmor)
}

func (s session) allowStockWarDroid() bool {
	return s.canUsePortraits() && s.stockModelAvailable(mods.ReplacesWarDroid)
}

func (s session) allowStockBlasterRifle() bool {
	return s.canUsePortraits() && s.stockModelAvailable(mods.ReplacesBlasterRifle)
}

func (s session) allowStockBastilaSuit() bool {
	return s.canUsePortraits() && s.stockModelAvailable(mods.ReplacesBastilaSuit)
}

// Panel emission works with both enhanced lighting modes, even
// without PBR, character improvements or an extra shader directory.
func (s session) canUsePanelLighting() bool {
	return s.base.Enhanced && s.enhancedLight()
}

func (s session) allowStockHawk() bool {
	return s.canUsePanelLighting() && s.stockModelAvailable(mods.ReplacesHawkPanel)
}

func (s session) allowStockForge() bool {
	return s.canUsePanelLighting() && s.stockModelAvailable(mods.ReplacesForgePanel)
}

func (s session) stockModelAvailable(replaces func(string) bool) bool {
	if s.p.K1R || (s.p.Russian && s.p.UseOverride) {
		return false
	}
	// Check only active built-in packs, including the selected ship
	// variant. Local packs record paths relative to their own folder.
	for _, pack := range s.profilePacks() {
		prefix, files := strings.TrimPrefix(pack.Path, "App/")+"/", s.base.Files
		if pack.Path == localPack {
			prefix, files = "", s.p.ModelFiles
		}
		for rel := range files {
			path, ok := strings.CutPrefix(rel, prefix)
			if !ok {
				continue
			}
			if name := mods.StockTarget(path); name != "" && replaces(name) {
				return false
			}
		}
	}
	return true
}

func (s session) carthPlan() portraitPlan {
	dir, prefix, files := s.portraitSource()
	var names []string
	for rel := range files {
		if name, ok := strings.CutPrefix(rel, prefix); ok {
			names = append(names, name)
		}
	}
	if !compare.CarthAvailable(names) {
		return portraitPlan{}
	}
	// Isolate the head replacement. No second pass on an already
	// detailed head, and no changes to the player's normal profile.
	return portraitPlan{pack: dir}
}

// Use the inventory already recorded by the launcher. No user files are
// scanned on the UI thread. Run checks the selected resources before use.
func (s session) portraitPlan() portraitPlan {
	// The comparison stages only Trask's assets. A mesh for another
	// character can pause People in the game but won't enter this profile.
	people := s.base.Enhanced && s.p.Detail.People
	p := portraitPlan{geometry: s.base.Enhanced && s.p.Geometry && !people, people: people, materials: s.p.Portraits && s.canUsePortraits()}
	dir, prefix, files := s.portraitSource()
	for rel := range files {
		name, ok := strings.CutPrefix(rel, prefix)
		if !ok || !compare.IsPortraitAsset(name) {
			continue
		}
		name = strings.ToLower(name)
		ext := filepath.Ext(name)
		if ext == ".mdl" {
			p.geometry, p.people = false, false
		}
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
		p.pack = dir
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
	return s.runPortrait(ctx, compare.Trask, compare.NoUniform, progress)
}

func (s session) portraitComparisonPlan(subject compare.Subject, uniform compare.Uniform) (portraitPlan, error) {
	var p portraitPlan
	switch subject {
	case compare.PFHC01, compare.PMHB05, compare.PFHA01, compare.CarthHair:
		// Generate only the built-in maps on the original head, even when
		// an external model is active or the in-game material is disabled.
		if !s.base.Enhanced {
			return portraitPlan{}, fmt.Errorf("Для сравнения материалов нужен движок Spire Light с поддержкой материалов.")
		}
		p = portraitPlan{materials: true}
	case compare.Carth:
		p = s.carthPlan()
		if !p.available() {
			return portraitPlan{}, fmt.Errorf("Подключите набор с моделью головы Карта и текстурой P_CarthH01 в разделе «Выбрать модели».")
		}
	default:
		if uniform != compare.NoUniform {
			path, err := mods.VerifiedCatalogPath(s.root, uniformID)
			if err != nil {
				return portraitPlan{}, err
			}
			p = portraitPlan{pack: path, uniform: true}
		} else {
			p = s.portraitPlan()
		}
	}
	if !p.available() {
		return portraitPlan{}, fmt.Errorf("Выберите голову Траска или форму Республики. В разделе «Графика» можно включить «Персонажи и одежда», сглаживание или «Кожа, глаза и волосы».")
	}
	return p, nil
}

func (s session) runPortrait(ctx context.Context, subject compare.Subject, uniform compare.Uniform, progress func(int, string)) (string, error) {
	if err := s.ready(); err != nil {
		return "", err
	}
	p, err := s.portraitComparisonPlan(subject, uniform)
	if err != nil {
		return "", err
	}
	if err := trusted(s.root, s.base); err != nil {
		return "", err
	}
	// Always use the main installation, even while K1R or Russian is selected.
	// Never prepare or persist a play session merely to render a comparison.
	defer s.afterPlayer()
	return compare.Run(ctx, compare.Config{
		Root: s.root, Exe: filepath.Join(s.root, playerPath),
		K1: s.base.K1, K2: s.base.K2, Pack: p.pack, Subject: subject, Uniform: uniform, Geometry: p.geometry,
		Settings: s.settings, Portraits: p.materials, People: p.people,
		MergeTransparency: s.p.MergeTransparency, GuardTransparency: s.layerGuard(), Edges: s.edgeFilters(), Motion: s.motionOptions(),
		Shaders: s.shaders(),
	}, progress)
}

func modelResult(reset, motion bool, files map[string]string) string {
	if reset {
		return "Локальный набор удалён"
	}
	// Only count files that survived source priority and were actually
	// installed, including the case where a browser renamed the download.
	var profiles, masks, meshes int
	for name := range files {
		if base, ok := strings.CutPrefix(name, "Override/"); ok && !strings.Contains(base, "/") && strings.HasSuffix(base, ".mdl") {
			if _, paired := files[strings.TrimSuffix(name, ".mdl")+".mdx"]; paired {
				meshes++
			}
		}
		if strings.HasPrefix(name, "models/") && strings.HasSuffix(name, ".toml") {
			profiles++
		}
		if strings.HasPrefix(name, "Override/") && strings.HasSuffix(name, "_slp.tga") {
			masks++
		}
	}
	if models, textures := weaponCounts(files); models+textures > 0 {
		summary := fmt.Sprintf("Оружие · модели %d", models)
		if models == 0 {
			summary = fmt.Sprintf("Оружие · только текстуры %d", textures)
		} else if textures > 0 {
			summary += fmt.Sprintf(", ещё текстур %d", textures)
		}
		if masks > 0 {
			summary += fmt.Sprintf(" · маски %d", masks)
		}
		if motion && profiles > 0 {
			summary += fmt.Sprintf(" · мимика %d", profiles)
		}
		return summary
	}
	if meshes > 0 {
		summary := fmt.Sprintf("Подключено моделей — %d.", meshes)
		if masks > 0 {
			summary += fmt.Sprintf(" Масок — %d.", masks)
		}
		if motion && profiles > 0 {
			summary += fmt.Sprintf(" Профилей мимики — %d.", profiles)
		}
		return summary
	}
	summary := fmt.Sprintf("Набор подключён. Масок — %d.", masks)
	if !motion {
		return summary
	}
	return fmt.Sprintf("%s Профилей мимики — %d.", summary, profiles)
}
