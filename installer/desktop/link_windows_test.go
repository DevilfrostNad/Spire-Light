package desktop

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// Use a disposable folder instead of touching the interactive user's desktop.
func TestNativeShortcut(t *testing.T) {
	folder := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	done, err := apartment()
	if err != nil {
		t.Fatal(err)
	}
	defer done()
	path, err := saveShortcut(folder, exe, "Запуск")
	if err != nil || path != filepath.Join(folder, "Запуск.lnk") {
		t.Fatalf("save: %q, %v", path, err)
	}
	data, err := os.ReadFile(path)
	play := []byte{'-', 0, '-', 0, 'p', 0, 'l', 0, 'a', 0, 'y', 0}
	if err != nil || len(data) < 76 || data[0] != 0x4c || !bytes.Contains(data, play) {
		t.Fatalf("not a play shortcut: %v", err)
	}
	if _, err := saveShortcut(folder, exe, "Запуск"); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("existing link must be left alone: %v", err)
	}
	files, err := os.ReadDir(folder)
	if err != nil || len(files) != 1 {
		t.Fatalf("left temporary files: %v", err)
	}
}
