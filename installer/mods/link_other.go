//go:build !windows

package mods

import "os"

func linked(st os.FileInfo) bool { return st.Mode()&os.ModeSymlink != 0 }
