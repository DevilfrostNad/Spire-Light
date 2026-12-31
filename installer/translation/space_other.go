//go:build !windows

package translation

// Only the Windows launcher measures available space. Always handle write errors.
func availableBytes(string) (uint64, bool) { return 0, false }
