//go:build !windows

package discover

// Non-Windows builds exercise the installer with test folders.
func steamRoots() []string { return nil }
func gogRoots() []string   { return nil }
func primaryGPU() string   { return "" }
