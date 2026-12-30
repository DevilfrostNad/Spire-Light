//go:build !windows

package characters

import "os"

func reparse(os.FileInfo) bool { return false }
