package translation

import (
	"path/filepath"
	"testing"
)

func TestAvailableBytes(t *testing.T) {
	dir := t.TempDir()
	if _, ok := availableBytes(dir); !ok {
		t.Fatal("no volume information for staging folder")
	}
	if _, ok := availableBytes(filepath.Join(dir, "missing")); ok {
		t.Fatal("missing directory reported available space")
	}
}
