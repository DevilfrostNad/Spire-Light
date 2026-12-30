package desktop

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestShortcutNameAndConflict(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "Моя игра.exe")
	if err := os.WriteFile(exe, []byte("test only"), 0600); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(dir, "Игра KOTOR.lnk")
	for _, name := range []string{"Игра KOTOR", "Игра KOTOR.lnk", "Игра KOTOR.LNK"} {
		if path, err := linkPath(dir, exe, name); err != nil || path != want {
			t.Errorf("name %q gave %q %v", name, path, err)
		}
	}
	for _, name := range []string{"", ".lnk", " ..", "abc.", "same ", "a/b", `a\b`, `C:game`, "line\nnext", "x*"} {
		if _, err := linkPath(dir, exe, name); err == nil {
			t.Errorf("unexpected valid name %q", name)
		}
	}
	if err := os.WriteFile(want, []byte("owned"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := linkPath(dir, exe, "Игра KOTOR"); !errors.Is(err, fs.ErrExist) {
		t.Errorf("expected a collision, got %v", err)
	}
	if contents, err := os.ReadFile(want); err != nil || string(contents) != "owned" {
		t.Fatal("existing shortcut changed")
	}
}

func TestShortcutTarget(t *testing.T) {
	dir := t.TempDir()
	for _, exe := range []string{"game.exe", filepath.Join(dir, "missing.exe"), filepath.Join(dir, "script.txt")} {
		if _, err := linkPath(dir, exe, "Game"); err == nil {
			t.Errorf("unexpected valid target %q", exe)
		}
	}
}
