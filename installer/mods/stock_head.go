package mods

import (
	"fmt"
	"os"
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

// ReplacesPFHC01 covers the same head across all five alignment textures.
// Inventory portraits (po_pfhc1*) are separate images, not model materials.
func ReplacesPFHC01(name string) bool {
	name = strings.ToLower(name)
	if !strings.HasPrefix(name, "pfhc01") {
		return false
	}
	switch name {
	case "pfhc01.mdl", "pfhc01.mdx", "pfhc01.glb", "pfhc01.kjkmdl.toml":
		return true
	}
	name = convertedTexture(name)
	for _, stage := range []string{"", "d1", "d2", "d3", "d"} {
		if replacesTexture(name, "pfhc01"+stage) {
			return true
		}
	}
	return false
}

// KJK converts textures/<name>.png to Override/<name>.tpc.
func convertedTexture(name string) string {
	if stem, ok := strings.CutSuffix(name, ".png"); ok {
		return stem + ".tpc"
	}
	return name
}

// Called only after overrideNames has checked the add-on root. KJK can
// replace meshes with a GLB, or build a model from a shapes sidecar alone.
// A TXI in textures/ needs a PNG there. A loose Override TXI is separate.
func (s *StockOptions) checkSources(folder string) error {
	children, err := os.ReadDir(folder)
	if err != nil {
		return err
	}
	for _, child := range children {
		dir := strings.ToLower(child.Name())
		if dir != "models" && dir != "textures" {
			continue
		}
		info, err := child.Info()
		if err != nil {
			return err
		}
		if linked(info) || !info.IsDir() {
			return fmt.Errorf("Проверьте папку %s в %s.", dir, folder)
		}
		files, err := os.ReadDir(filepath.Join(folder, child.Name()))
		if err != nil {
			return err
		}
		for _, file := range files {
			name := strings.ToLower(file.Name())
			if dir == "textures" && !strings.HasSuffix(name, ".png") ||
				dir == "models" && !strings.HasSuffix(name, ".glb") && !strings.HasSuffix(name, ".kjkmdl.toml") {
				continue
			}
			if s.PFHC01 && ReplacesPFHC01(name) {
				s.PFHC01 = false
			}
			if s.Forge && ReplacesForgePanel(name) {
				s.Forge = false
			}
			if !s.PFHC01 && !s.Forge {
				return nil
			}
		}
	}
	return nil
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

// ReplacesBastilaSuit matches the original suit and its first texture.
// Head replacements and other outfits can load alongside it.
func ReplacesBastilaSuit(name string) bool {
	return replacesModel(name, "p_bastilabb", "01")
}

// ReplacesBlasterRifle matches variant 001. The model and diffuse texture
// share the numbered resource name, unlike character outfits.
func ReplacesBlasterRifle(name string) bool {
	return replacesModel(name, "w_blstrrfl_001", "")
}

// ReplacesHawkPanel checks only the models and textures carrying the
// illuminated screens. Other Ebon Hawk resources can load independently.
func ReplacesHawkPanel(name string) bool {
	name = strings.ToLower(name)
	if part, ok := strings.CutPrefix(name, "m12aa_01"); ok {
		ext := filepath.Ext(part)
		room := strings.TrimSuffix(part, ext)
		return (ext == ".mdl" || ext == ".mdx") && len(room) == 1 && strings.Contains("bcdfghijkmnop", room)
	}
	return replacesTexture(name, "leh_scre01") || replacesTexture(name, "leh_scre02") ||
		replacesTexture(name, "leh_scre03") || replacesTexture(name, "leh_panel01")
}

// ReplacesForgePanel checks the Star Forge console's room model or screen.
func ReplacesForgePanel(name string) bool {
	name = strings.ToLower(name)
	switch name {
	case "m45ab_07e.mdl", "m45ab_07e.mdx", "m45ab_07e.glb", "m45ab_07e.kjkmdl.toml":
		return true
	}
	return replacesTexture(convertedTexture(name), "lsf_scre01")
}

func replacesModel(name, model, variant string) bool {
	name = strings.ToLower(name)
	return name == model+".mdl" || name == model+".mdx" || replacesTexture(name, model+variant)
}

func replacesTexture(name, base string) bool {
	if suffix, ok := strings.CutPrefix(name, base); ok && stockTexture(name) {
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
// The zero value suppresses all stock materials without affecting other add-ons.
type StockOptions struct {
	Head, Uniform, Armor, WarDroid, Hawk, Suit, Rifle, PFHC01, Forge bool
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
	case HawkID:
		return s.Hawk
	case BastilaSuitID:
		return s.Suit
	case BlasterRifleID:
		return s.Rifle
	case PFHC01ID:
		return s.PFHC01
	case ForgeID:
		return s.Forge
	}
	return true
}

// StockHeadAvailable checks other active add-ons even before the local
// hair pack is installed. The launcher checks built-in layers separately.
func StockHeadAvailable(root string, full bool) (bool, error) {
	stock, err := StockAvailable(root, full, StockOptions{Head: true})
	return stock.Head, err
}

// StockUniformAvailable checks the original male Republic uniform without
// requiring the local trim pack to be installed.
func StockUniformAvailable(root string, full bool) (bool, error) {
	stock, err := StockAvailable(root, full, StockOptions{Uniform: true})
	return stock.Uniform, err
}

// StockArmorAvailable also works before the local armor pack is installed.
func StockArmorAvailable(root string, full bool) (bool, error) {
	stock, err := StockAvailable(root, full, StockOptions{Armor: true})
	return stock.Armor, err
}

// StockWarDroidAvailable checks replacements even before pack installation.
func StockWarDroidAvailable(root string, full bool) (bool, error) {
	stock, err := StockAvailable(root, full, StockOptions{WarDroid: true})
	return stock.WarDroid, err
}

// StockHawkAvailable checks the original cockpit screens and panels.
func StockHawkAvailable(root string, full bool) (bool, error) {
	stock, err := StockAvailable(root, full, StockOptions{Hawk: true})
	return stock.Hawk, err
}

// StockForgeAvailable checks the original Star Forge console before install.
func StockForgeAvailable(root string, full bool) (bool, error) {
	stock, err := StockAvailable(root, full, StockOptions{Forge: true})
	return stock.Forge, err
}

// StockAvailable checks all requested materials against active add-ons in
// one catalog read, regardless of which stock packs are installed.
func StockAvailable(root string, full bool, wanted StockOptions) (StockOptions, error) {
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
		folder := filepath.Join(dir, item.ID)
		names, err := overrideNames(folder)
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
			if wanted.Hawk && ReplacesHawkPanel(name) {
				wanted.Hawk = false
			}
			if wanted.Suit && ReplacesBastilaSuit(name) {
				wanted.Suit = false
			}
			if wanted.Rifle && ReplacesBlasterRifle(name) {
				wanted.Rifle = false
			}
			if wanted.PFHC01 && ReplacesPFHC01(name) {
				wanted.PFHC01 = false
			}
			if wanted.Forge && ReplacesForgePanel(name) {
				wanted.Forge = false
			}
			if wanted == noStock {
				return wanted, nil
			}
		}
		if wanted.PFHC01 || wanted.Forge {
			if err := wanted.checkSources(folder); err != nil {
				return StockOptions{}, err
			}
			if wanted == noStock {
				return wanted, nil
			}
		}
	}
	return wanted, nil
}
