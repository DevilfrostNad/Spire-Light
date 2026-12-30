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

func runtimeUnavailable(uint32, string) bool { return false }
