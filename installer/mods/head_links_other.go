//go:build !windows

package mods

import (
	"os"
	"syscall"
)

func openHeadFile(path string) (*os.File, error) { return os.Open(path) }

func singleHeadLink(f *os.File) (bool, error) {
	info, err := f.Stat()
	if err != nil {
		return false, err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && st.Nlink == 1, nil
}
