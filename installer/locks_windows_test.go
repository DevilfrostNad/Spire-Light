package main

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"testing"
	"time"
)

// A player can hold both the executable and a settings file while
// exiting. A single attempt must defer the entire read in that case.
// Keeping both handles open makes the ordering independent of timers.
func TestSnapshotChecksPlayerBeforeMutableFiles(t *testing.T) {
	setup, opts := testInstaller(t)
	installTest(t, setup, opts)
	before, err := setup.snapshot()
	testOK(t, err)
	lock := func(file string, share uint32) func() {
		t.Helper()
		p, err := syscall.UTF16PtrFromString(filepath.Join(setup.root, file))
		testOK(t, err)
		h, err := syscall.CreateFile(p, syscall.GENERIC_READ, share, nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
		testOK(t, err)
		closeHandle := sync.OnceFunc(func() { testOK(t, syscall.CloseHandle(h)) })
		t.Cleanup(closeHandle)
		return closeHandle
	}
	releasePlayer := lock(playerPath, syscall.FILE_SHARE_READ)
	releaseSettings := lock(configPath, 0)
	if _, err := existing(setup.root, configPath); err == nil {
		t.Fatal("expected settings lock")
	}
	state, err := setup.readSnapshot()
	if err != errPlayerBusy || state.settings != nil || state.profile != nil || state.launcher != nil {
		t.Fatalf("read user files before the player exited: %v", err)
	}
	releaseSettings()
	const updated = `{"volume":"56"}`
	settings := filepath.Join(setup.root, configPath)
	testOK(t, os.WriteFile(settings, []byte(updated), 0600))
	releasePlayer()
	if err := setup.confirm(before); err == nil || err == errPlayerBusy || readTest(t, settings) != updated {
		t.Fatalf("missed settings saved at exit: %v", err)
	}
}

// A read-only sharing mode emulates the running game image.
func TestSetupWaitsForTransientPlayerLock(t *testing.T) {
	for _, name := range []string{"uninstall", "upgrade", "persistent", "changed"} {
		t.Run(name, func(t *testing.T) {
			setup, opts := testInstaller(t)
			rec := installTest(t, setup, opts)
			exe := filepath.Join(setup.root, playerPath)
			before, err := setup.snapshot()
			testOK(t, err)
			hash, err := fileDigest(exe)
			testOK(t, err)
			path, err := syscall.UTF16PtrFromString(exe)
			testOK(t, err)
			handle, err := syscall.CreateFile(path, syscall.GENERIC_READ, syscall.FILE_SHARE_READ,
				nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
			testOK(t, err)
			release := sync.OnceFunc(func() { _ = syscall.CloseHandle(handle) })
			defer release()
			if !running(exe) {
				t.Fatal("expected image lock")
			}
			const updated = "{\"volume\":\"56\"}"
			settings := filepath.Join(setup.root, configPath)
			if name != "persistent" {
				done := make(chan error, 1)
				time.AfterFunc(100*time.Millisecond, func() {
					var err error
					if name == "changed" {
						err = os.WriteFile(settings, []byte(updated), 0600)
					}
					release()
					done <- err
				})
				defer func() { testOK(t, <-done) }()
			}
			switch name {
			case "upgrade":
				testOK(t, setup.upgrade(rec))
				_, err := readRecord(setup.root)
				testOK(t, err)
			case "uninstall":
				testOK(t, setup.uninstall())
				missingTest(t, exe)
			case "changed":
				err := setup.confirm(before)
				if err == nil || err == errPlayerBusy || readTest(t, settings) != updated {
					t.Fatalf("missed concurrent change: %v", err)
				}
			case "persistent":
				if err := setup.uninstall(); err != errPlayerBusy {
					t.Fatalf("uninstall with live player: %v", err)
				}
				release()
				testOK(t, setup.confirm(before))
				now, err := fileDigest(exe)
				testOK(t, err)
				if hash != now {
					t.Fatal("live player changed")
				}
			}
		})
	}
}

func TestWindowsUpdateLocks(t *testing.T) {
	for _, name := range []string{"temporary", "persistent"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			stage := filepath.Join(root, "staging")
			for _, part := range []string{"App/data.txt", configPath} {
				putTest(t, filepath.Join(root, part), "old")
				putTest(t, filepath.Join(stage, part), "new")
			}
			f, err := os.Open(filepath.Join(stage, configPath))
			testOK(t, err)
			defer f.Close()
			if name == "temporary" {
				timer := time.AfterFunc(180*time.Millisecond, func() { _ = f.Close() })
				defer timer.Stop()
			}
			err = replace(root, stage, []string{"App", configPath})
			want := "new"
			if name == "persistent" {
				if err == nil {
					t.Fatal("locked file replaced")
				}
				want = "old"
			} else {
				testOK(t, err)
			}
			for _, part := range []string{"App/data.txt", configPath} {
				if readTest(t, filepath.Join(root, part)) != want {
					t.Fatal(part)
				}
			}
		})
	}
}

func TestJobWaitsForPlayerWithoutRepeatingWork(t *testing.T) {
	for _, name := range []string{"released", "cancelled", "persistent"} {
		t.Run(name, func(t *testing.T) {
			s := session{root: t.TempDir()}
			exe := filepath.Join(s.root, playerPath)
			putTest(t, exe, "temporary fixture")
			path, err := syscall.UTF16PtrFromString(exe)
			testOK(t, err)
			// A real Windows handle that accepts readers but denies write access.
			handle, err := syscall.CreateFile(path, syscall.GENERIC_READ, syscall.FILE_SHARE_READ,
				nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
			testOK(t, err)
			closeFile := sync.OnceFunc(func() { _ = syscall.CloseHandle(handle) })
			defer closeFile()
			if s.ready() != errPlayerBusy {
				t.Fatal("expected a locked file")
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if name != "persistent" {
				action := closeFile
				if name == "cancelled" {
					action = cancel
				}
				timer := time.AfterFunc(100*time.Millisecond, action)
				defer timer.Stop()
			}
			calls := 0
			next, err := s.runJob(ctx, func(ctx context.Context, got session, report func(int, string)) (func(), error) {
				calls++
				testOK(t, got.ready())
				// Even a busy result from the actual job must not cause another attempt.
				return nil, errPlayerBusy
			}, nil)
			want, count := errPlayerBusy, 0
			if name == "cancelled" {
				want = context.Canceled
			} else if name == "released" {
				count = 1
			}
			if err != want || calls != count || next != nil {
				t.Fatalf("job called %d times, result %v", calls, err)
			}
			if readTest(t, exe) != "temporary fixture" {
				t.Fatal("player changed")
			}
		})
	}
}

// The new profile becomes locked after commit, just before a later step
// fails. Restore the independent App directory even if the profile cannot move.
func TestWindowsLockDuringRollback(t *testing.T) {
	root, stage, backup := t.TempDir(), t.TempDir(), t.TempDir()
	putTest(t, filepath.Join(backup, playerPath), "old player")
	putTest(t, filepath.Join(backup, profilePath), "old profile")
	putTest(t, filepath.Join(root, playerPath), "new player")
	putTest(t, filepath.Join(root, profilePath), "locked profile")
	putTest(t, filepath.Join(root, "User/saves/slot"), "save")
	var moves []movedPath
	for _, p := range []string{"App", profilePath} {
		src, dst, bak := filepath.Join(stage, p), filepath.Join(root, p), filepath.Join(backup, p)
		testOK(t, os.MkdirAll(filepath.Dir(src), 0700))
		old, err := moveIdentity(bak)
		testOK(t, err)
		newer, err := moveIdentity(dst)
		testOK(t, err)
		moves = append(moves, movedPath{dst, bak, old}, movedPath{src, dst, newer})
	}
	f, err := os.Open(filepath.Join(root, profilePath))
	testOK(t, err)
	defer f.Close()
	if err := undoMoves(moves); err == nil {
		t.Fatal("locked profile moved")
	}
	if readTest(t, filepath.Join(backup, profilePath)) != "old profile" ||
		readTest(t, filepath.Join(root, profilePath)) != "locked profile" ||
		readTest(t, filepath.Join(root, playerPath)) != "old player" ||
		readTest(t, filepath.Join(stage, playerPath)) != "new player" ||
		readTest(t, filepath.Join(root, "User/saves/slot")) != "save" {
		t.Fatal("partial recovery failed")
	}
}

func TestRuntimeDiagnostic(t *testing.T) {
	root := t.TempDir()
	const missing = 0xc0000135
	if !runtimeUnavailable(missing, root) || runtimeUnavailable(missing, "") || runtimeUnavailable(1, root) {
		t.Fatal("incorrect runtime diagnosis")
	}
	putTest(t, filepath.Join(root, "System32", "VCRUNTIME140.dll"), "present")
	if runtimeUnavailable(missing, root) {
		t.Fatal("masked unrelated runtime issue")
	}
}
