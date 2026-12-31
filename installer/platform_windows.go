package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"
)

func hideConsole(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x08000000}
}

func reparse(info os.FileInfo) bool {
	d, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return info.Mode()&os.ModeSymlink != 0 || (ok && d.FileAttributes&0x400 != 0)
}

// A running image cannot be opened for writing. Do not replace a live engine.
func running(exe string) bool {
	f, err := os.OpenFile(exe, os.O_WRONLY, 0)
	if err == nil {
		f.Close()
		return false
	}
	return !os.IsNotExist(err)
}

func instanceLock() (func(), bool) {
	name, _ := syscall.UTF16PtrFromString("Local\\SpireLight-Setup-8C3A10B7")
	h, _, err := syscall.NewLazyDLL("kernel32.dll").NewProc("CreateMutexW").Call(0, 0, uintptr(unsafe.Pointer(name)))
	return func() {
		if h != 0 {
			syscall.CloseHandle(syscall.Handle(h))
		}
	}, h != 0 && err != syscall.ERROR_ALREADY_EXISTS
}

// A freshly executed image can remain briefly locked by Windows, including
// after Wait returns. Retry only lock-related Win32 errors, including during
// rollback. Never terminate the holder or delete the target to force a move.
func movePath(from, to string) error {
	return retryMove(from, to, os.Rename)
}

// MoveFile without MOVEFILE_REPLACE_EXISTING leaves a newly created file
// alone, including when a lock is released between two attempts.
func moveVacant(from, to string) error {
	src, err := syscall.UTF16PtrFromString(from)
	if err != nil {
		return err
	}
	dst, err := syscall.UTF16PtrFromString(to)
	if err != nil {
		return err
	}
	return retryMove(from, to, func(_, _ string) error {
		if err := syscall.MoveFile(src, dst); err != nil {
			return &os.LinkError{Op: "move", Old: from, New: to, Err: err}
		}
		return nil
	})
}

func retryMove(from, to string, rename func(string, string) error) error {
	deadline := time.Now().Add(5 * time.Second)
	for delay := 40 * time.Millisecond; ; delay = min(delay*2, 400*time.Millisecond) {
		err := rename(from, to)
		if err == nil || time.Now().After(deadline) {
			return err
		}
		if !errors.Is(err, syscall.ERROR_ACCESS_DENIED) && !errors.Is(err, syscall.Errno(32)) && !errors.Is(err, syscall.Errno(33)) {
			return err
		}
		time.Sleep(delay)
	}
}

// Do not mistake unrelated KJK errors for a missing MSVC runtime. Probe only
// after Windows reports STATUS_DLL_NOT_FOUND, never load a DLL to detect it.
func runtimeUnavailable(code uint32, root string) bool {
	if code != 0xc0000135 || !filepath.IsAbs(root) {
		return false
	}
	_, err := os.Stat(filepath.Join(root, "System32", "VCRUNTIME140.dll"))
	return os.IsNotExist(err)
}
