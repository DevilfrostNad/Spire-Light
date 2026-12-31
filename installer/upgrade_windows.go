package main

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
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

// Keep the downloaded EXE read-only through the final digest check, UI
// handoff and process creation. The caller owns cleanup until Start succeeds.
func withVerifiedInstaller(ctx context.Context, path string, r feed.Release, start func(*exec.Cmd) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return withInstallerLock(path, func() error {
		if err := feed.Verify(ctx, r, path); err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		cmd := exec.Command(path, "--apply-release", version, r.SHA256)
		cmd.Dir = filepath.Dir(path)
		return start(cmd)
	})
}

func withInstallerLock(path string, fn func() error) error {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	handle, err := syscall.CreateFile(name, syscall.GENERIC_READ, syscall.FILE_SHARE_READ,
		nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return err
	}
	defer syscall.CloseHandle(handle)
	return fn()
}

// Acknowledge a window action on the UI thread. The worker keeps the
// launcher busy, so the existing event timer can recover a lost wake-up.
func (h *hub) upgradeStep(ctx context.Context, action func()) error {
	done := make(chan struct{})
	h.async(func() {
		defer close(done)
		if ctx.Err() == nil {
			action()
		}
	})
	<-done
	return ctx.Err()
}

// Run on the update worker. Present any mod notices before starting the
// installer's 20-second wait for this launcher to release its instance lock.
func (h *hub) beginUpgrade(ctx context.Context, path string, r feed.Release, notices []string, progress func(int, string)) (err error) {
	defer func() {
		if err != nil {
			_ = feed.Cleanup(path)
		}
	}()
	if len(notices) > 0 {
		if err := h.upgradeStep(ctx, func() {
			alert(h.hwnd, strings.Join(notices, "\n\n"), 0x40)
		}); err != nil {
			return err
		}
	}
	progress(100, "Повторно проверяем установщик перед запуском…")
	return withVerifiedInstaller(ctx, path, r, func(cmd *exec.Cmd) error {
		// Respect Cancel even if the click arrived during final verification.
		// Once the handoff is committed the installer owns the next step.
		if err := h.upgradeStep(ctx, func() {
			h.cancel = nil
			enableWin.Call(h.cancelButton, 0)
			h.message("Запускаем установщик…")
		}); err != nil {
			return err
		}
		if err := cmd.Start(); err != nil {
			return err
		}
		_ = cmd.Process.Release()
		return nil
	})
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
