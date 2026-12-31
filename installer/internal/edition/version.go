// Package edition keeps the launcher, setup record and PE resource in sync.
package edition

const (
	Version       = "1.5.0-preview.2"
	Setup         = "Spire-Light-Setup-" + Version + "-x64.exe"
	Label         = "Spire Light  1.5 P2"
	MajorMinor    = 1<<16 | 5
	PatchRevision = 0<<16 | 2
)
