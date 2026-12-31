package mods

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const ProfileCount = 3
const profileFormat = "spire-addons-v1"

// Only the ordered set of enabled external layers belongs to a profile.
// Always use current, verified catalog entries to write the live index.
type profile struct {
	Format  string
	Enabled []installed
}

type ProfileInfo struct {
	Present  bool
	Count    int
	revision [32]byte
}

func profileName(slot int) string { return fmt.Sprintf(".spire-profile-%d.json", slot) }

func readProfile(dir string, slot int) (profile, ProfileInfo, error) {
	var p profile
	var info ProfileInfo
	if slot < 1 || slot > ProfileCount {
		return p, info, errors.New("Нет такого профиля модов.")
	}
	if dir == "" {
		return p, info, nil
	}
	path := filepath.Join(dir, profileName(slot))
	st, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return p, info, nil
	}
	invalid := fmt.Errorf("Не удалось прочитать профиль модов № %d. Проверьте файл %s.", slot, profileName(slot))
	if err != nil || !st.Mode().IsRegular() || linked(st) || st.Size() > 2<<20 {
		return p, info, invalid
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return p, info, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if !json.Valid(raw) || dec.Decode(&p) != nil || p.Format != profileFormat || p.Enabled == nil || len(p.Enabled) > maxMods {
		return p, info, invalid
	}
	seen := map[string]bool{}
	for _, it := range p.Enabled {
		if _, err := hex.DecodeString(it.Digest); err != nil || len(it.Digest) != 64 || !validEntry(it.Entry) || !it.Enabled || seen[it.ID] {
			return p, info, invalid
		}
		seen[it.ID] = true
	}
	return p, ProfileInfo{Present: true, Count: len(p.Enabled), revision: sha256.Sum256(raw)}, nil
}

// ProfileStatus avoids hashing package data on the UI thread.
func ProfileStatus(root string, slot int) (ProfileInfo, error) {
	mu.Lock()
	defer mu.Unlock()
	dir, err := library(root, false)
	if err != nil {
		return ProfileInfo{}, err
	}
	_, info, err := readProfile(dir, slot)
	return info, err
}

func (p profile) verify(ctx context.Context, dir string) error {
	checked := catalog{Schema: 1}
	for _, it := range p.Enabled {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := verify(dir, it); err != nil {
			return err
		}
		if err := checkNexusConflicts(dir, filepath.Join(dir, it.ID), checked, it.ID); err != nil {
			return err
		}
		checked.Items = append(checked.Items, it)
	}
	return ctx.Err()
}

// EditProfile can only save or apply a slot whose revision the UI displayed.
// Stale slots, missing packs and cancelled reads leave the old list intact.
func EditProfile(ctx context.Context, root string, slot int, shown ProfileInfo, save bool) error {
	mu.Lock()
	defer mu.Unlock()
	if slot < 1 || slot > ProfileCount {
		return errors.New("Нет такого профиля модов.")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	dir, err := library(root, save)
	if err != nil {
		return err
	}
	old, info, err := readProfile(dir, slot)
	if err != nil {
		return err
	}
	stale := errors.New("Профиль модов изменился. Откройте список заново.")
	if info != shown {
		return stale
	}
	c, err := load(dir)
	if err != nil {
		return err
	}
	next := profile{Format: profileFormat, Enabled: []installed{}}
	if save {
		for _, item := range c.Items {
			if item.Enabled {
				next.Enabled = append(next.Enabled, item)
			}
		}
	} else {
		if !info.Present {
			return errors.New("Сначала сохраните профиль модов.")
		}
		for _, wanted := range old.Enabled {
			n := c.find(wanted.ID)
			if n < 0 {
				return fmt.Errorf("Для профиля нужен мод %s версии %s. Список не изменён.", wanted.ID, wanted.Version)
			}
			current := c.Items[n]
			current.Enabled = true
			if current != wanted {
				return fmt.Errorf("Изменился пакет %s. Проверьте версию и сохраните профиль заново.", wanted.ID)
			}
			next.Enabled = append(next.Enabled, current)
		}
	}
	if err = next.verify(ctx, dir); err != nil {
		return err
	}
	if _, now, err := readProfile(dir, slot); err != nil || now != info {
		return stale
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if save {
		return writeList(dir, profileName(slot), next)
	}
	// Keep every other package installed, in its previous relative order.
	restored := catalog{Schema: c.Schema, Items: next.Enabled}
	selected := map[string]bool{}
	for _, it := range next.Enabled {
		selected[it.ID] = true
	}
	for _, it := range c.Items {
		if !selected[it.ID] {
			it.Enabled = false
			restored.Items = append(restored.Items, it)
		}
	}
	return restored.save(dir)
}
