package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestOfflineMaskEditor(t *testing.T) {
	root := t.TempDir()
	first, err := prepareMaskEditor(root)
	testOK(t, err)
	if filepath.Dir(first) != filepath.Join(root, "User", "Tools") {
		t.Fatal(first)
	}
	if again, err := prepareMaskEditor(root); err != nil || again != first {
		t.Fatal(again, err)
	}
	data, err := os.ReadFile(first)
	testOK(t, err)
	if !bytes.Equal(data, maskEditor) || !bytes.Contains(data, []byte("connect-src 'none'")) ||
		!bytes.Contains(data, []byte("function encodeMask(")) || bytes.Contains(data, []byte("https://")) {
		t.Fatal("editor missing, network-capable or different from embedded copy")
	}
	data[0] ^= 1
	testOK(t, os.WriteFile(first, data, 0600))
	if _, err := prepareMaskEditor(root); err == nil {
		t.Fatal("opened modified editor")
	}
	after, err := os.ReadFile(first)
	testOK(t, err)
	if !bytes.Equal(after, data) {
		t.Fatal("overwrote a changed file")
	}
}

func TestMaskEditorRejectsLinks(t *testing.T) {
	root := t.TempDir()
	dst := t.TempDir()
	if err := os.Symlink(dst, filepath.Join(root, "User")); err != nil {
		t.Skip(err)
	}
	if _, err := prepareMaskEditor(root); err == nil {
		t.Fatal("followed directory link")
	}
	missingTest(t, filepath.Join(dst, "Tools"))
}
