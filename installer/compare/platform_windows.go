package compare

import (
	"os"
	"os/exec"
	"syscall"
)

func hideConsole(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x08000000}
}

func linked(st os.FileInfo) bool {
	a, ok := st.Sys().(*syscall.Win32FileAttributeData)
	return st.Mode()&os.ModeSymlink != 0 || (ok && a.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0)
}
