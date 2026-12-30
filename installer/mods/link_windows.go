package mods

import (
	"os"
	"syscall"
)

func linked(st os.FileInfo) bool {
	details, ok := st.Sys().(*syscall.Win32FileAttributeData)
	return st.Mode()&os.ModeSymlink != 0 || ok && details.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0
}
