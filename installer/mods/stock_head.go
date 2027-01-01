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
	if !strings.HasPrefix(name, "p_carthh01") || !component(name) {
		return false
	}
	switch filepath.Ext(name) {
	case ".tga", ".tpc", ".txi":
		return true
	}
	return false
}

// StockHeadAvailable checks other active add-ons even before the local
// hair pack is installed. The launcher checks built-in layers separately.
func StockHeadAvailable(root string, full bool) (bool, error) {
	mu.Lock()
	defer mu.Unlock()
	dir, err := library(root, false)
	if err != nil {
		return false, err
	}
	c, err := load(dir)
	if err != nil {
		return false, err
	}
	return c.stockHeadAvailable(dir, full)
}

// Caller holds mu. Inspect names only. The runtime still verifies each
// selected layer before returning the generated profile.
func (c catalog) stockHeadAvailable(dir string, full bool) (bool, error) {
	for _, item := range c.Items {
		if item.ID == CarthHairID || !item.active(full) {
			continue
		}
		names, err := overrideNames(filepath.Join(dir, item.ID))
		if err != nil {
			return false, err
		}
		for _, name := range names {
			if ReplacesCarthHead(name) {
				return false, nil
			}
		}
	}
	return true, nil
}
