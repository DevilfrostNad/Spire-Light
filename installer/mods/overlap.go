package mods

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// Pack describes an enabled launcher layer relative to the installation.
// The caller supplies only built-in paths checked for reparse points.
type Pack struct{ ID, Path string }

func resourceKey(name string) string {
	key := overrideKey(name)
	switch ext := filepath.Ext(key); ext {
	case ".mdl", ".mdx":
		return strings.TrimSuffix(key, ext) + ".model"
	}
	return key
}

// OverlapReport compares top-level Override names only. It never opens the
// assets or changes load order. One resource can consist of multiple files.
// Count it once across all packs and show the first two layers that share it.
func OverlapReport(ctx context.Context, root string, full bool, builtins []Pack) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	mu.Lock()
	defer mu.Unlock()
	dir, err := library(root, false)
	if err != nil {
		return "", err
	}
	c, err := load(dir)
	if err != nil {
		return "", err
	}
	packs := slices.Clone(builtins)
	for _, item := range c.Items {
		if item.active(full) {
			packs = append(packs, Pack{item.ID, filepath.Join("User", "Addons", item.ID)})
		}
	}
	type owner struct {
		index  int
		name   string
		shared bool
	}
	seen := map[string]owner{}
	total := 0
	var lines []string
	const limit = 6
	for i, p := range packs {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if !filepath.IsLocal(p.Path) {
			return "", fmt.Errorf("Проверьте путь пакета %s.", p.ID)
		}
		names, err := overrideNames(filepath.Join(root, p.Path))
		if err != nil {
			return "", err
		}
		for _, name := range names {
			if err := ctx.Err(); err != nil {
				return "", err
			}
			key := resourceKey(name)
			prev, ok := seen[key]
			if !ok {
				seen[key] = owner{index: i, name: name}
				continue
			}
			if prev.index == i || prev.shared {
				continue
			}
			prev.shared = true
			seen[key] = prev
			total++
			if len(lines) < limit {
				lines = append(lines, fmt.Sprintf("• %.42s / %.40s  →  %.42s / %.40s", packs[prev.index].ID, prev.name, p.ID, name))
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	header := fmt.Sprintf("Включено пакетов Spire Light и дополнений — %d.\nОбщих ресурсов в Override — %d.", len(packs), total)
	if total > 0 {
		header += "\n\n" + strings.Join(lines, "\n")
		if n := total - len(lines); n > 0 {
			header += fmt.Sprintf("\nЕщё %d.", n)
		}
		header += "\n\nСтрелка показывает порядок первых двух пакетов. Сравните их по отдельности. Для проверки временно отключите один из них."
	}
	return header + "\n\nСверены только имена файлов внутри Override пакетов. TGA, TPC и TXI одной текстуры учитываются вместе, как и MDL с MDX одной модели. Файлы игры, перевод и K1R не проверялись.", nil
}
