//go:build !windows

package main

import (
	"os"
	"os/exec"
)

func hideConsole(*exec.Cmd)         {}
func reparse(info os.FileInfo) bool { return info.Mode()&os.ModeSymlink != 0 }
func running(string) bool           { return false }
func main()                         {}

func movePath(from, to string) error { return os.Rename(from, to) }

// Non-Windows build for local tests. The shipped Windows implementation
// checks the destination in the move itself.
func moveVacant(from, to string) error {
	if _, err := os.Lstat(to); err == nil {
		return &os.PathError{Op: "move", Path: to, Err: os.ErrExist}
	} else if !os.IsNotExist(err) {
		return err
	}
	return movePath(from, to)
}

func runtimeUnavailable(uint32, string) bool { return false }
