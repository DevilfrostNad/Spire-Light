package mods

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// KJK resolves textures by resource stem. An old TPC can hide a TGA even
// when the TGA's layer is later. Inspect names only, never follow links.
func overrideKey(name string) string {
	key := strings.ToLower(name)
	switch ext := filepath.Ext(key); ext {
	case ".tga", ".tpc", ".txi":
		return strings.TrimSuffix(key, ext) + ".texture"
	}
	return key
}

func overrides(folder string) (map[string]string, error) {
	names, err := overrideNames(folder)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, name := range names {
		out[overrideKey(name)] = name
	}
	return out, nil
}

func overrideNames(folder string) ([]string, error) {
	var out []string
	st, err := os.Lstat(folder)
	if err != nil {
		return nil, err
	}
	if linked(st) || !st.IsDir() {
		return nil, fmt.Errorf("Проверьте папку %s.", folder)
	}
	children, err := os.ReadDir(folder)
	if err != nil {
		return nil, err
	}
	for _, child := range children {
		if !strings.EqualFold(child.Name(), "override") {
			continue
		}
		info, err := child.Info()
		if err != nil {
			return nil, err
		}
		if linked(info) || !info.IsDir() {
			return nil, fmt.Errorf("Проверьте Override в %s.", folder)
		}
		files, err := os.ReadDir(filepath.Join(folder, child.Name()))
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			out = append(out, f.Name())
		}
	}
	return out, nil
}

// Preserve intentional load order between native KJK packs. For a Nexus
// import, also catch conflicts if a competing pack is re-enabled later.
func checkNexusConflicts(dir, folder string, c catalog, id string) error {
	var next map[string]string
	isNexus := (Entry{ID: id}).IsNexus()
	for _, other := range c.Items {
		if other.ID == id || !other.Enabled || (!isNexus && !other.IsNexus()) {
			continue
		}
		var err error
		if next == nil {
			next, err = overrides(folder)
			if err != nil {
				return err
			}
		}
		current, err := overrides(filepath.Join(dir, other.ID))
		if err != nil {
			return err
		}
		for key, name := range current {
			if _, ok := next[key]; ok {
				return fmt.Errorf("Файл %s уже используется в «%s». Сначала отключите этот мод.", name, other.Name)
			}
		}
	}
	return nil
}

// A layer after Override must not hide K1R's global variables.
func CheckRestoration(root string) error {
	mu.Lock()
	defer mu.Unlock()
	dir, err := library(root, false)
	if err != nil {
		return err
	}
	c, err := load(dir)
	if err != nil {
		return err
	}
	for _, item := range c.Items {
		if !item.Enabled {
			continue
		}
		names, err := overrides(filepath.Join(dir, item.ID))
		if err != nil {
			return err
		}
		if _, ok := names["globalcat.2da"]; ok {
			return fmt.Errorf("Мод «%s» заменяет globalcat.2da. Отключите его перед запуском K1R.", item.Name)
		}
	}
	return nil
}
