//go:build !windows

package compare

import (
	"os"
	"os/exec"
)

func hideConsole(*exec.Cmd)      {}
func linked(st os.FileInfo) bool { return st.Mode()&os.ModeSymlink != 0 }
