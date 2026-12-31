package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"spirelight/feed"
)

// Use the actual release binary and the disposable installation from
// TestSetupEXE. No downloads, old binaries, real libraries or desktop links.
func smokeHandoff(t *testing.T, ctx context.Context, exe, local, root string, old installation) {
	t.Helper()
	old.Version = "1.1.0"
	testOK(t, writeRecord(root, old))
	base, err := filepath.EvalSymlinks(os.TempDir())
	testOK(t, err)
	work, err := os.MkdirTemp(base, feed.TempPrefix)
	testOK(t, err)
	defer os.RemoveAll(work)
	path := filepath.Join(work, "Spire-Light-Setup-"+version+"-x64.exe")
	testOK(t, copyLauncher(exe, path))
	hash, err := fileDigest(path)
	testOK(t, err)
	child := exec.CommandContext(ctx, path, "--apply-release", old.Version, hash)
	child.Env = append(os.Environ(), "LOCALAPPDATA="+local)
	child.Dir = work
	testOK(t, withInstallerLock(path, func() error {
		checkReadLock(t, path)
		return child.Start()
	}))
	testOK(t, child.Wait())
	now, err := readRecord(root)
	testOK(t, err)
	if now.Version != version || now.Preset != "lite" || now.Files["Spire Light.exe"] != hash {
		t.Fatal("incorrect upgraded copy")
	}
	// Only close a window that belongs to the new EXE in this test's
	// private directory, after confirming the path via its process handle.
	k := syscall.NewLazyDLL("kernel32.dll")
	const queryLimitedInformation = 0x1000
	for end := time.Now().Add(25 * time.Second); time.Now().Before(end); time.Sleep(150 * time.Millisecond) {
		hwnd, _, _ := user32.NewProc("FindWindowW").Call(uintptr(unsafe.Pointer(windowClass)), 0)
		if hwnd == 0 {
			continue
		}
		var pid uint32
		user32.NewProc("GetWindowThreadProcessId").Call(hwnd, uintptr(unsafe.Pointer(&pid)))
		process, err := syscall.OpenProcess(queryLimitedInformation|syscall.SYNCHRONIZE, false, pid)
		if err != nil {
			continue
		}
		var name [4096]uint16
		n := uint32(len(name))
		ok, _, _ := k.NewProc("QueryFullProcessImageNameW").Call(uintptr(process), 0, uintptr(unsafe.Pointer(&name[0])), uintptr(unsafe.Pointer(&n)))
		if ok == 0 || !strings.EqualFold(syscall.UTF16ToString(name[:n]), filepath.Join(root, launcherPath)) {
			syscall.CloseHandle(process)
			continue
		}
		defer syscall.CloseHandle(process)
		postMsg.Call(hwnd, 0x10, 0, 0)
		status, err := syscall.WaitForSingleObject(process, 15000)
		testOK(t, err)
		if status != 0 {
			t.Fatal("restarted launcher did not close")
		}
		missingTest(t, path)
		t.Log("Verified automated installer handoff, restart and cleanup")
		return
	}
	t.Fatal("no restarted launcher")
}
