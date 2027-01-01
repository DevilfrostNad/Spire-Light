package mods

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

type stockMaterial struct {
	id  string
	add func(string) (Entry, error)
}

var stockMaterials = [...]stockMaterial{
	{PFHC01ID, AddPFHC01},
	{PMHB05ID, AddPMHB05},
	{PFHA01ID, AddPFHA01},
	{CarthHairID, AddCarthHair},
	{TraskHairID, AddTraskHair},
	{RepublicTrimID, AddRepublicTrim},
	{SithPlateID, AddSithPlate},
	{WarDroidID, AddWarDroid},
	{BastilaSuitID, AddBastilaSuit},
	{BlasterRifleID, AddBlasterRifle},
	{HawkID, AddHawkPanels},
	{ForgeID, AddForgeConsole},
}

// StockSet lists the selected IDs in the order used by AddStockSet.
func StockSet(allowed StockOptions) []string {
	var ids []string
	for _, m := range stockMaterials {
		if allowed.allows(m.id) {
			ids = append(ids, m.id)
		}
	}
	return ids
}

// Caller holds mu. An installed ID is reserved even if disabled or missing
// on disk. A second pass may narrow the selection but never expand it.
func stockPlan(root string, full bool, allowed StockOptions, candidates []stockMaterial) (string, catalog, []stockMaterial, error) {
	dir, err := library(root, true)
	if err != nil {
		return "", catalog{}, nil, err
	}
	c, err := load(dir)
	if err != nil {
		return "", catalog{}, nil, err
	}
	var missing []stockMaterial
	for _, m := range candidates {
		if allowed.allows(m.id) && c.find(m.id) < 0 {
			missing = append(missing, m)
		}
	}
	if len(missing) == 0 {
		return dir, c, nil, nil
	}
	selected, _, err := c.resolveQuanon(dir, full)
	if err != nil {
		return "", catalog{}, nil, err
	}
	available, err := selected.stockAvailable(dir, full, allowed)
	if err != nil {
		return "", catalog{}, nil, err
	}
	plan := missing[:0]
	for _, m := range missing {
		if !available.allows(m.id) {
			continue
		}
		target := filepath.Join(dir, m.id)
		if _, err := os.Lstat(target); err == nil {
			return "", catalog{}, nil, fmt.Errorf("Папка %s уже существует. Она сохранена.", target)
		} else if !os.IsNotExist(err) {
			return "", catalog{}, nil, err
		}
		plan = append(plan, m)
	}
	if len(c.Items)+len(plan) > maxMods {
		return "", catalog{}, nil, fmt.Errorf("Достигнут предел в %d модов.", maxMods)
	}
	return dir, c, plan, nil
}

// AddStockSet appends missing, compatible local materials in one catalog
// update. Existing entries, their order and saved profiles stay untouched.
func AddStockSet(ctx context.Context, root string, full bool, allowed StockOptions) ([]Entry, error) {
	if ctx.Err() != nil || allowed == (StockOptions{}) {
		return nil, ctx.Err()
	}
	mu.Lock()
	dir, _, plan, err := stockPlan(root, full, allowed, stockMaterials[:])
	mu.Unlock()
	if err != nil {
		return nil, err
	}
	if len(plan) == 0 || ctx.Err() != nil {
		return nil, ctx.Err()
	}

	// Each existing generator calls Import, which takes mu itself. Use a
	// private library on the destination volume until all imports succeed.
	tmp, err := os.MkdirTemp(dir, ".spire-stock-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	var generated []Entry
	for _, m := range plan {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		entry, err := m.add(tmp)
		if err != nil {
			return nil, err
		}
		if entry.ID != m.id || !entry.Enabled {
			return nil, fmt.Errorf("Не удалось подготовить материал %s.", m.id)
		}
		generated = append(generated, entry)
	}

	mu.Lock()
	defer mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	dir, c, pending, err := stockPlan(root, full, allowed, plan)
	if err != nil {
		return nil, err
	}
	if len(pending) == 0 || ctx.Err() != nil {
		return nil, ctx.Err()
	}
	staging, err := library(tmp, false)
	if err != nil {
		return nil, err
	}
	prepared, err := load(staging)
	if err != nil {
		return nil, err
	}
	if len(prepared.Items) != len(generated) {
		return nil, errors.New("Изменился список подготовленных материалов.")
	}
	for i, item := range prepared.Items {
		if item.Entry != generated[i] || item.Managed {
			return nil, fmt.Errorf("Изменился подготовленный материал %s.", generated[i].ID)
		}
	}

	var added []Entry
	rollback := func(cause error) ([]Entry, error) {
		for i := len(added) - 1; i >= 0; i-- {
			id := added[i].ID
			cause = errors.Join(cause, os.Rename(filepath.Join(dir, id), filepath.Join(staging, id)))
		}
		return nil, cause
	}
	for _, m := range pending {
		if err := ctx.Err(); err != nil {
			return rollback(err)
		}
		item := prepared.Items[prepared.find(m.id)]
		if err := verify(staging, item); err != nil {
			return rollback(err)
		}
		src := filepath.Join(staging, item.ID)
		if err := checkNexusConflicts(dir, src, c, item.ID); err != nil {
			return rollback(err)
		}
		if err := ctx.Err(); err != nil {
			return rollback(err)
		}
		if err := os.Rename(src, filepath.Join(dir, item.ID)); err != nil {
			return rollback(err)
		}
		c.Items = append(c.Items, item)
		added = append(added, item.Entry)
	}
	if err := ctx.Err(); err != nil {
		return rollback(err)
	}
	if err := c.save(dir); err != nil {
		return rollback(err)
	}
	return added, nil
}
