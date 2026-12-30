package main

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"spirelight/feed"
)

// The new installer runs outside App. Wait for the old UI to release the
// per-user instance mutex instead of killing a launcher or replacing a live EXE.
func acquire(wait bool) (func(), bool) {
	end := time.Now().Add(20 * time.Second)
	for {
		release, ok := instanceLock()
		if ok || !wait || time.Now().After(end) {
			return release, ok
		}
		release()
		time.Sleep(120 * time.Millisecond)
	}
}
func beginUpgrade(path string, r feed.Release) error {
	if err := feed.Verify(context.Background(), r, path); err != nil {
		return err
	}
	cmd := exec.Command(path, "--apply-release", version, r.SHA256)
	cmd.Dir = filepath.Dir(path)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
func (s installer) applyRelease(previous, expected string) error {
	// This local executable may itself be a preview during the installer
	// smoke test. Network upgrades always select stable releases only.
	target, _, preview := strings.Cut(version, "-preview.")
	if preview && strings.Contains(previous, "-preview.") {
		return fmt.Errorf("Предварительные версии устанавливаются вручную.")
	}
	if !s.data.patched() || !feed.Newer(target, previous) || !strings.HasPrefix(filepath.Base(filepath.Dir(s.self)), feed.TempPrefix) ||
		filepath.Base(s.self) != "Spire-Light-Setup-"+version+"-x64.exe" {
		return fmt.Errorf("Обновление не подходит для этой установки.")
	}
	hash, err := fileDigest(s.self)
	if err != nil || hash != expected {
		return fmt.Errorf("Не совпала контрольная сумма обновления.")
	}
	i, err := readRecord(s.root)
	if err != nil {
		return err
	}
	if i.Version != previous || !i.Enhanced {
		return fmt.Errorf("Состав установки изменился. Откройте лаунчер заново.")
	}
	if err = s.upgrade(i); err != nil {
		return err
	}
	child := exec.Command(filepath.Join(s.root, launcherPath), "--after-update", s.self)
	child.Dir = s.root
	if err = child.Start(); err != nil {
		return err
	}
	return child.Process.Release()
}
func finishUpdate(root, previous string) {
	i, err := readRecord(root)
	if err != nil || i.Version != version {
		return
	}
	if filepath.Base(previous) != "Spire-Light-Setup-"+version+"-x64.exe" || !strings.HasPrefix(filepath.Base(filepath.Dir(previous)), feed.TempPrefix) {
		return
	}
	// Only clean an identical copy in the updater's private temp folder.
	if hash, err := fileDigest(previous); err == nil && hash == i.Files["Spire Light.exe"] {
		for n := 0; n < 12; n++ {
			if feed.Cleanup(previous) == nil {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
}
