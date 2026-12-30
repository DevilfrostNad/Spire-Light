package main

import (
	"os"
	"os/exec"
	"syscall"
	"unsafe"
)

func hideConsole(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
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
