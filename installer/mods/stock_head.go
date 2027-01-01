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
	return replacesModel(name, "n_repsold", "01")
}

// ReplacesSithArmor checks the shared K1 soldier model and the third
// texture variant only. The first and second textures can coexist with it.
func ReplacesSithArmor(name string) bool {
	return replacesModel(name, "n_sithsoldier", "03")
}

// ReplacesWarDroid checks the K1 war droid and the Dantooine guard texture.
func ReplacesWarDroid(name string) bool {
	return replacesModel(name, "c_drdwar", "04")
}

func replacesModel(name, model, variant string) bool {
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

// StockOptions allows individual stock materials in the runtime profile.
// The zero value suppresses all four without affecting other add-ons.
type StockOptions struct {
	Head, Uniform, Armor, WarDroid bool
}

func (s StockOptions) allows(id string) bool {
	switch id {
	case CarthHairID:
		return s.Head
	case RepublicTrimID:
		return s.Uniform
	case SithPlateID:
		return s.Armor
	case WarDroidID:
		return s.WarDroid
	}
	return true
}

// StockHeadAvailable checks other active add-ons even before the local
// hair pack is installed. The launcher checks built-in layers separately.
func StockHeadAvailable(root string, full bool) (bool, error) {
	stock, err := queryStock(root, full, StockOptions{Head: true})
	return stock.Head, err
}

// StockUniformAvailable checks the original male Republic uniform without
// requiring the local trim pack to be installed.
func StockUniformAvailable(root string, full bool) (bool, error) {
	stock, err := queryStock(root, full, StockOptions{Uniform: true})
	return stock.Uniform, err
}

// StockArmorAvailable also works before the local armor pack is installed.
func StockArmorAvailable(root string, full bool) (bool, error) {
	stock, err := queryStock(root, full, StockOptions{Armor: true})
	return stock.Armor, err
}

// StockWarDroidAvailable checks replacements even before pack installation.
func StockWarDroidAvailable(root string, full bool) (bool, error) {
	stock, err := queryStock(root, full, StockOptions{WarDroid: true})
	return stock.WarDroid, err
}

func queryStock(root string, full bool, wanted StockOptions) (StockOptions, error) {
	mu.Lock()
	defer mu.Unlock()
	dir, err := library(root, false)
	if err != nil {
		return StockOptions{}, err
	}
	c, err := load(dir)
	if err != nil {
		return StockOptions{}, err
	}
	return c.stockAvailable(dir, full, wanted)
}

// Caller holds mu. Inspect each add-on at most once, even when all stock
// materials are requested. The runtime still verifies each selected layer.
func (c catalog) stockAvailable(dir string, full bool, wanted StockOptions) (StockOptions, error) {
	var noStock StockOptions
	if wanted == noStock {
		return wanted, nil
	}
	for _, item := range c.Items {
		if !item.active(full) || !noStock.allows(item.ID) {
			continue
		}
		names, err := overrideNames(filepath.Join(dir, item.ID))
		if err != nil {
			return StockOptions{}, err
		}
		for _, name := range names {
			if wanted.Head && ReplacesCarthHead(name) {
				wanted.Head = false
			}
			if wanted.Uniform && ReplacesRepublicUniform(name) {
				wanted.Uniform = false
			}
			if wanted.Armor && ReplacesSithArmor(name) {
				wanted.Armor = false
			}
			if wanted.WarDroid && ReplacesWarDroid(name) {
				wanted.WarDroid = false
			}
			if wanted == noStock {
				return wanted, nil
			}
		}
	}
	return wanted, nil
}
