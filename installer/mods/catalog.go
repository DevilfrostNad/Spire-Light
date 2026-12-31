package mods

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"spirelight/feed"
)

// Catalog returns only the mods that the launcher itself downloaded. A ZIP
// imported by hand is never silently adopted, even with an identical mod ID.
func Catalog(root string) (map[string]Entry, error) {
	mu.Lock()
	defer mu.Unlock()
	dir, err := library(root, false)
	if err != nil {
		return nil, err
	}
	c, err := load(dir)
	if err != nil {
		return nil, err
	}
	out := map[string]Entry{}
	for _, v := range c.Items {
		if v.Managed {
			out[v.ID] = v.Entry
		}
	}
	return out, nil
}

// VerifiedCatalogPath checks a managed item even if it is currently off.
// It does not activate the item or change the player's load order.
func VerifiedCatalogPath(root, id string) (string, error) {
	mu.Lock()
	defer mu.Unlock()
	dir, c, n, err := lookup(root, id)
	if err != nil {
		return "", err
	}
	item := c.Items[n]
	if !item.Managed {
		return "", errors.New("Для сравнения нужна копия мода из каталога.")
	}
	if err := verify(dir, item); err != nil {
		return "", err
	}
	return filepath.Join(dir, item.ID), nil
}

// InstallCatalog validates the downloaded payload independently from the
// transport. Roll the folder back if committing the index fails.
func InstallCatalog(root, source, id, version string, update bool) error {
	mu.Lock()
	defer mu.Unlock()
	if !feed.Newer(version, "0.0.0") {
		return errors.New("Неподдерживаемая версия мода.")
	}
	dir, err := library(root, true)
	if err != nil {
		return err
	}
	c, err := load(dir)
	if err != nil {
		return err
	}
	staging, err := os.MkdirTemp(dir, ".spire-catalog-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(staging)
	item, err := pack(source, staging)
	if err != nil {
		return err
	}
	if item.ID != id || item.Version != version {
		return errors.New("Идентификатор или версия мода не совпали с каталогом.")
	}
	item.Managed = true
	n := c.find(id)
	dest := filepath.Join(dir, id)
	backup := ""
	if n < 0 || c.Items[n].Enabled {
		if err = checkNexusConflicts(dir, staging, c, id); err != nil {
			return err
		}
	}
	if n < 0 {
		if update || len(c.Items) >= maxMods {
			return errors.New("Список дополнений изменился. Откройте каталог заново.")
		}
		if _, err = os.Lstat(dest); !os.IsNotExist(err) {
			return fmt.Errorf("Папка %s уже занята.", dest)
		}
		c.Items = append(c.Items, item)
	} else {
		old := c.Items[n]
		if !update || !old.Managed {
			return errors.New("Уже есть локальная копия с этим ID. Она сохранена.")
		}
		if !feed.Newer(version, old.Version) {
			return errors.New("Обновление не требуется.")
		}
		if err = verify(dir, old); err != nil {
			return err
		}
		item.Enabled = old.Enabled
		c.Items[n] = item
		stash, err := os.MkdirTemp(dir, ".spire-backup-")
		if err != nil {
			return err
		}
		defer os.Remove(stash) // A failed rollback must never erase the old copy.
		backup = filepath.Join(stash, id)
		if err = os.Rename(dest, backup); err != nil {
			return err
		}
	}
	rollback := func(cause error) error {
		if backup != "" {
			if restore := os.Rename(backup, dest); restore != nil {
				return errors.Join(cause, fmt.Errorf("Предыдущая копия в %s. %w", backup, restore))
			}
		}
		return cause
	}
	if err = os.Rename(staging, dest); err != nil {
		return rollback(err)
	}
	if err = c.save(dir); err != nil {
		return rollback(errors.Join(err, os.Rename(dest, staging)))
	}
	if backup != "" {
		return os.RemoveAll(backup)
	}
	return nil
}
