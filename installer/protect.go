package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
)

// Resolve links in existing parents before creating any directories.
func destination(path string) (string, error) {
	path = filepath.Clean(path)
	if !filepath.IsAbs(path) {
		return "", fmt.Errorf("Для установки требуется полный путь.")
	}
	parent := path
	for {
		_, err := os.Lstat(parent)
		if err == nil {
			break
		}
		if !os.IsNotExist(err) || parent == filepath.Dir(parent) {
			return "", err
		}
		parent = filepath.Dir(parent)
	}
	base, err := filepath.EvalSymlinks(parent)
	if err != nil {
		return "", err
	}
	tail, err := filepath.Rel(parent, path)
	if err != nil {
		return "", err
	}
	return filepath.Join(base, tail), nil
}

type snapshot struct {
	previous                    installation
	settings, profile, launcher []byte
}

// Re-read every input after a transient player lock. Retrying just
// previous() could keep settings that changed while the image was busy.
// Never retry a move, removal or a partially completed installation.
func (s installer) snapshot() (snapshot, error) {
	var state snapshot
	err := retryPlayerBusy(context.Background(), func() error {
		var err error
		state, err = s.readSnapshot()
		return err
	})
	return state, err
}

func (s installer) readSnapshot() (snapshot, error) {
	var state snapshot
	if _, err := os.Lstat(filepath.Join(s.root, pendingUpgrade)); !os.IsNotExist(err) {
		if err != nil {
			return state, err
		}
		return state, fmt.Errorf("Есть незавершённое обновление. Закройте лаунчер и запустите установщик заново.")
	}
	// A shutting-down player can flush settings and release its image
	// between two syscalls. Wait for the image and the inventory check
	// before sampling any of the three mutable inputs.
	var err error
	if state.previous, err = s.previous(); err != nil {
		return state, err
	}
	if state.settings, err = existing(s.root, configPath); err != nil {
		return state, err
	}
	if state.profile, err = existing(s.root, profilePath); err != nil {
		return state, err
	}
	if state.launcher, err = existing(s.root, prefsPath); err != nil {
		return state, err
	}
	// A new player may have started while we were reading the files.
	if state.previous.Product != "" && running(filepath.Join(s.root, playerPath)) {
		return state, errPlayerBusy
	}
	return state, nil
}

func (s installer) confirm(state snapshot) error {
	now, err := s.snapshot()
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(now, state) {
		return fmt.Errorf("Во время проверки состав установки или настройки изменились. Закройте игру и повторите попытку.")
	}
	return nil
}
