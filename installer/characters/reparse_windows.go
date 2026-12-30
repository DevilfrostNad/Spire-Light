package characters

import (
	"os"
	"syscall"
)

// Directory junctions and some other reparse points are not ModeSymlink.
func reparse(info os.FileInfo) bool {
	attr, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return ok && attr.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0
}
