package benchmark

import (
	"os"
	"os/exec"
	"syscall"
)

func hideConsole(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x08000000} // CREATE_NO_WINDOW
}
func linked(st os.FileInfo) bool {
	d, ok := st.Sys().(*syscall.Win32FileAttributeData)
	return st.Mode()&os.ModeSymlink != 0 || (ok && d.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0)
}
