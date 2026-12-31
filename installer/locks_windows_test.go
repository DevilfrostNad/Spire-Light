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

// Go's default Windows sharing mode permits reads and writes but not
// deletes. Hold a staged settings file open after the old App is moved.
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
