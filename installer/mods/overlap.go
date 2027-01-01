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

// OverlapReport compares Override names, simple 2DA record keys and module
// looks. Only looks have a whole-file winner identified by this report.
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
	c, relief, err := c.resolveQuanon(dir, full)
	if err != nil {
		return "", err
	}
	packs := slices.Clone(builtins)
	for _, item := range c.Items {
		if item.active(full) {
			packs = append(packs, Pack{item.ID, filepath.Join("User", "Addons", item.ID)})
		}
	}
	var records recordScan
	var report overlaps
	report.files = make(map[string]owner)
	report.cells = make(map[cell]owner)
	report.tables = make(map[string]tableOrigins)
	for _, p := range packs {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if !filepath.IsLocal(p.Path) {
			return "", fmt.Errorf("Проверьте путь пакета %s.", p.ID)
		}
		folder := filepath.Join(root, p.Path)
		if err := report.looks.read(ctx, root, p); err != nil {
			return "", err
		}
		names, err := scanResources(folder, true)
		if err != nil {
			return "", err
		}
		for _, name := range names {
			if err := ctx.Err(); err != nil {
				return "", err
			}
			report.override(p.ID, name)
		}
		before := records.skipped
		if err := records.read(ctx, folder, func(c cell) { report.patch(p.ID, c) }); err != nil {
			return "", err
		}
		if records.skipped > before && report.partial == "" {
			report.partial = p.ID
		}
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	summary := report.summary(len(packs), records)
	if relief != "" {
		summary = relief + "\n" + summary
	}
	return summary, nil
}

type owner struct {
	id, name string
	shared   bool
}

type tableOrigins struct {
	file, patch string
	shared      bool
}

type overlaps struct {
	looks                                  lookScan
	partial                                string
	files                                  map[string]owner
	cells                                  map[cell]owner
	tables                                 map[string]tableOrigins
	sharedFiles, sharedCells, sharedTables int
	lines                                  []string
}

func (r *overlaps) example(format string, args ...any) {
	if len(r.lines) < 6 {
		r.lines = append(r.lines, fmt.Sprintf("• "+format, args...))
	}
}

func (r *overlaps) override(id string, resource resourceName) {
	name, key := resource.source, resourceKey(resource.target)
	if table, ok := strings.CutSuffix(key, ".2da"); ok {
		r.table(table, id, false)
	}
	prev, ok := r.files[key]
	if !ok {
		r.files[key] = owner{id: id, name: name}
		return
	}
	if prev.id == id || prev.shared {
		return
	}
	prev.shared = true
	r.files[key] = prev
	r.sharedFiles++
	r.example("%.42s / %.40s  →  %.42s / %.40s", prev.id, prev.name, id, name)
}

func (r *overlaps) patch(id string, c cell) {
	r.table(c.table, id, true)
	prev, ok := r.cells[c]
	if !ok {
		r.cells[c] = owner{id: id}
		return
	}
	if prev.id == id || prev.shared {
		return
	}
	prev.shared = true
	r.cells[c] = prev
	r.sharedCells++
	r.example("%.32s / %.32s / %.32s · %.32s → %.32s", c.table, c.row, c.field, prev.id, id)
}

// Keep both origins for packs supplying a whole table and individual cells.
// Count a table once, only when two distinct packs touch it in different ways.
func (r *overlaps) table(name, id string, patch bool) {
	o := r.tables[name]
	if o.shared {
		return
	}
	prev := o.patch
	if patch {
		prev = o.file
		if o.patch == "" {
			o.patch = id
		}
	} else if o.file == "" {
		o.file = id
	}
	if prev != "" && prev != id {
		o.shared = true
		r.sharedTables++
		r.example("%.64s.2da (Override и records) · %.32s → %.32s", name, prev, id)
	}
	r.tables[name] = o
}

func (r *overlaps) summary(packs int, records recordScan) string {
	header := fmt.Sprintf("Включено пакетов Spire Light и дополнений — %d.\nОбщих ресурсов в Override — %d.", packs, r.sharedFiles)
	if records.files > 0 || records.skipped > 0 {
		header += fmt.Sprintf("\nЯчеек 2DA в records — %d. Общих — %d.\nТаблиц, которые один пакет заменяет целиком, а другой правит по ячейкам — %d.", len(r.cells), r.sharedCells, r.sharedTables)
	}
	if records.skipped > 0 {
		header += fmt.Sprintf("\nПроверка неполная. Пропущено файлов и папок в records — %d. Первый пакет с пропусками — %.64s.", records.skipped, r.partial)
	}
	if total := r.sharedFiles + r.sharedCells + r.sharedTables; total > 0 {
		header += "\n\n" + strings.Join(r.lines, "\n")
		if n := total - len(r.lines); n > 0 {
			header += fmt.Sprintf("\nЕщё %d.", n)
		}
		header += "\n\nСтрелка показывает порядок пакетов. Для сравнения временно отключите один из них."
	}
	return header + r.looks.summary() + "\n\nСверены имена в Override и замены из models и textures. В records учтены простые правки ячеек 2DA без сравнения значений. Файлы игры, перевод и K1R не проверялись."
}
