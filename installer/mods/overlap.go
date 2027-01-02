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
	report, _, err := OverlapReportWithStock(ctx, root, full, builtins, allStockOptions())
	return report, err
}

// OverlapReportWithStock applies the same launcher restrictions as
// LayersWithStock. Return the resolved materials for the per-pack notes
// without scanning the same external resources a second time.
func OverlapReportWithStock(ctx context.Context, root string, full bool, builtins []Pack, allowed StockOptions) (string, StockOptions, error) {
	var noStock StockOptions
	if err := ctx.Err(); err != nil {
		return "", noStock, err
	}
	mu.Lock()
	defer mu.Unlock()
	dir, err := library(root, false)
	if err != nil {
		return "", noStock, err
	}
	c, err := load(dir)
	if err != nil {
		return "", noStock, err
	}
	// Count user selections before applying the preset or a temporary
	// dependency pause. Manually disabled packs belong in neither count.
	selected := len(builtins)
	for _, item := range c.Items {
		if item.Enabled {
			selected++
		}
	}
	c, relief, err := c.resolveQuanon(dir, full)
	if err != nil {
		return "", noStock, err
	}
	pauseProtocol, protocol, err := c.protocolOverlap(root, dir, full, builtins)
	if err != nil {
		return "", noStock, err
	}
	stock := c.selectedStock(full, allowed)
	packs := slices.Clone(builtins)
	for _, item := range c.Items {
		if item.active(full) && !(pauseProtocol && item.ID == protocolID) {
			packs = append(packs, Pack{item.ID, filepath.Join("User", "Addons", item.ID)})
		}
	}
	var records recordScan
	var report overlaps
	report.files = make(map[string]owner)
	report.cells = make(map[cell]owner)
	report.tables = make(map[string]tableOrigins)
	for i, p := range packs {
		if err := ctx.Err(); err != nil {
			return "", noStock, err
		}
		if !filepath.IsLocal(p.Path) {
			return "", noStock, fmt.Errorf("Проверьте путь пакета %s.", p.ID)
		}
		folder := filepath.Join(root, p.Path)
		if err := report.looks.read(ctx, root, p); err != nil {
			return "", noStock, err
		}
		names, err := scanResources(folder, true)
		if err != nil {
			return "", noStock, err
		}
		// The launcher has already accounted for its built-in layers.
		// Stock materials never suppress themselves or one another.
		external := i >= len(builtins) && noStock.allows(p.ID)
		for _, name := range names {
			if err := ctx.Err(); err != nil {
				return "", noStock, err
			}
			if external && stock != noStock {
				stock.excludeReplacement(name.target)
			}
			report.override(p.ID, name)
		}
		before := records.skipped
		if err := records.read(ctx, folder, func(c cell) { report.patch(p.ID, c) }); err != nil {
			return "", noStock, err
		}
		if records.skipped > before && report.partial == "" {
			report.partial = p.ID
		}
	}
	if err := ctx.Err(); err != nil {
		return "", noStock, err
	}
	// Count layers only after every replacement is known. Keep potential
	// overlaps in the report even for a material paused by a later layer.
	active := len(builtins)
	for _, p := range packs[len(builtins):] {
		if stock.allows(p.ID) {
			active++
		}
	}
	summary := report.summary(active, selected-active, records)
	if active < len(packs) {
		summary += "\nПри поиске пересечений учтены и приостановленные материалы Spire Light."
	}
	if relief != "" {
		summary = relief + "\n" + summary
	}
	if protocol != "" {
		summary = protocol + "\n" + summary
	}
	return summary, stock, nil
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

func (r *overlaps) summary(active, paused int, records recordScan) string {
	header := fmt.Sprintf("Активных пакетов Spire Light и дополнений — %d. На паузе — %d.\nОбщих ресурсов в Override — %d.", active, paused, r.sharedFiles)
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
