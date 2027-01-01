package mods

import (
	"path/filepath"
	"strings"
)

// ReplacesCarthHead matches a single K1 Override basename, including
// companion maps for the original diffuse variant. Clothing is independent.
func ReplacesCarthHead(name string) bool {
	name = strings.ToLower(name)
	if name == "p_carthh.mdl" || name == "p_carthh.mdx" {
		return true
	}
	return strings.HasPrefix(name, "p_carthh01") && stockTexture(name)
}

// ReplacesRepublicUniform matches the male K1 uniform, including companion
// maps for its first texture. The female uniform uses a distinct model.
func ReplacesRepublicUniform(name string) bool {
	return replacesOutfit(name, "n_repsold", "01")
}

// ReplacesSithArmor checks the shared K1 soldier model and the third
// texture variant only. The first and second textures can coexist with it.
func ReplacesSithArmor(name string) bool {
	return replacesOutfit(name, "n_sithsoldier", "03")
}

func replacesOutfit(name, model, variant string) bool {
	name = strings.ToLower(name)
	if name == model+".mdl" || name == model+".mdx" {
		return true
	}
	if suffix, ok := strings.CutPrefix(name, model+variant); ok && stockTexture(name) {
		switch strings.TrimSuffix(suffix, filepath.Ext(name)) {
		case "", "_n", "_rm", "_h", "_e", "_slp", "_b", "_bump", "b", "n", "bump":
			return true
		}
	}
	return false
}

func stockTexture(name string) bool {
	switch filepath.Ext(name) {
	case ".tga", ".tpc", ".txi":
		return component(name)
	}
	return false
}

type stockMaterials struct {
	head, uniform, armor bool
}

// StockHeadAvailable checks other active add-ons even before the local
// hair pack is installed. The launcher checks built-in layers separately.
func StockHeadAvailable(root string, full bool) (bool, error) {
	stock, err := queryStock(root, full, stockMaterials{head: true})
	return stock.head, err
}

// StockUniformAvailable checks the original male Republic uniform without
// requiring the local trim pack to be installed.
func StockUniformAvailable(root string, full bool) (bool, error) {
	stock, err := queryStock(root, full, stockMaterials{uniform: true})
	return stock.uniform, err
}

// StockArmorAvailable also works before the local armor pack is installed.
func StockArmorAvailable(root string, full bool) (bool, error) {
	stock, err := queryStock(root, full, stockMaterials{armor: true})
	return stock.armor, err
}

func queryStock(root string, full bool, wanted stockMaterials) (stockMaterials, error) {
	mu.Lock()
	defer mu.Unlock()
	dir, err := library(root, false)
	if err != nil {
		return stockMaterials{}, err
	}
	c, err := load(dir)
	if err != nil {
		return stockMaterials{}, err
	}
	return c.stockAvailable(dir, full, wanted)
}

// Caller holds mu. Inspect each add-on at most once, even when all stock
// materials are requested. The runtime still verifies each selected layer.
func (c catalog) stockAvailable(dir string, full bool, wanted stockMaterials) (stockMaterials, error) {
	if wanted == (stockMaterials{}) {
		return wanted, nil
	}
	for _, item := range c.Items {
		if item.ID == CarthHairID || item.ID == RepublicTrimID || item.ID == SithPlateID || !item.active(full) {
			continue
		}
		names, err := overrideNames(filepath.Join(dir, item.ID))
		if err != nil {
			return stockMaterials{}, err
		}
		for _, name := range names {
			if wanted.head && ReplacesCarthHead(name) {
				wanted.head = false
			}
			if wanted.uniform && ReplacesRepublicUniform(name) {
				wanted.uniform = false
			}
			if wanted.armor && ReplacesSithArmor(name) {
				wanted.armor = false
			}
			if wanted == (stockMaterials{}) {
				return wanted, nil
			}
		}
	}
	return wanted, nil
}
