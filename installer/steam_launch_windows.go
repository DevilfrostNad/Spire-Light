package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

// Steam starts the installed launcher as a wrapper around KOTOR I. Keep
// its instance lock until the last KJK exits, including the first import.
// No UI, update lookup or file picker is needed for a healthy installation.
func launchFromSteam(root string, command []string) error {
	i, err := readRecord(root)
	if err != nil {
		return err
	}
	if err := checkSteamK1(i.K1, command, os.Getenv("SteamAppId"), os.Getenv("SteamGameId")); err != nil {
		return err
	}
	s, err := loadSession(root, i)
	if err != nil {
		return err
	}
	if err := s.prepare(context.Background()); err != nil {
		return err
	}
	cmd, err := s.playerCommand()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("Не удалось запустить KJK. %w", err)
	}
	pid := uint32(cmd.Process.Pid)
	if err := cmd.Wait(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return gameExit(uint32(exit.ExitCode()))
		}
		return err
	}
	return waitForRestart(pid, cmd.Path)
}

// Keep the player's status without leaving an error dialog or a launcher
// running after a game crash.
type gameExit uint32

func (e gameExit) Error() string { return fmt.Sprintf("Код завершения KJK — %d.", e) }

// KJK 0.26.1 spawns its replacement before exiting (setup::restart and
// session_flow::restart_into_menu). Take one snapshot per exit, not a
// background poll. Only a direct child with the same full image path can
// extend the session. A second installation, browser or updater cannot.
func kjkReplacement(parent uint32, path string) (syscall.Handle, uint32, error) {
	snapshot, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return 0, 0, err
	}
	defer syscall.CloseHandle(snapshot)
	var entry syscall.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err = syscall.Process32First(snapshot, &entry); err == nil; err = syscall.Process32Next(snapshot, &entry) {
		if entry.ParentProcessID != parent || !strings.EqualFold(syscall.UTF16ToString(entry.ExeFile[:]), filepath.Base(path)) {
			continue
		}
		const queryLimitedInformation = 0x1000
		h, openErr := syscall.OpenProcess(queryLimitedInformation|syscall.SYNCHRONIZE, false, entry.ProcessID)
		if openErr != nil {
			continue // Short-lived child already exited.
		}
		var image [32768]uint16
		n := uint32(len(image))
		ok, _, _ := kernel32.NewProc("QueryFullProcessImageNameW").Call(uintptr(h), 0,
			uintptr(unsafe.Pointer(&image[0])), uintptr(unsafe.Pointer(&n)))
		if ok != 0 && strings.EqualFold(syscall.UTF16ToString(image[:n]), path) {
			return h, entry.ProcessID, nil
		}
		syscall.CloseHandle(h)
	}
	if errors.Is(err, syscall.ERROR_NO_MORE_FILES) {
		return 0, 0, nil
	}
	return 0, 0, err
}

func waitForRestart(parent uint32, path string) error {
	for {
		h, pid, err := kjkReplacement(parent, path)
		if err != nil || h == 0 {
			return err
		}
		status, err := syscall.WaitForSingleObject(h, syscall.INFINITE)
		var code uint32
		if err == nil && status == syscall.WAIT_OBJECT_0 {
			err = syscall.GetExitCodeProcess(h, &code)
		}
		syscall.CloseHandle(h)
		if err != nil {
			return err
		}
		if status != syscall.WAIT_OBJECT_0 {
			return fmt.Errorf("Не удалось дождаться перезапуска KJK (Windows %d).", status)
		}
		if code != 0 {
			return gameExit(code)
		}
		parent = pid
	}
}
