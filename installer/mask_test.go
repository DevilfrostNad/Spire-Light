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

func TestOfflineDetailViewer(t *testing.T) {
	if _, err := resources.ReadFile("assets/detail.html"); err != nil && os.Getenv("SPIRE_PACKAGED_TEST") != "1" {
		t.Skip("run go run ./resources before testing the embedded 3D viewer")
	}
	root := t.TempDir()
	path, err := prepareDetailViewer(root)
	testOK(t, err)
	if path != filepath.Join(root, "User", "Tools", "Spire-Light-Detail-"+version+".html") {
		t.Fatal(path)
	}
	original, err := os.ReadFile("../experimental/detail/Spire-Light-Detail.html")
	testOK(t, err)
	data, err := os.ReadFile(path)
	testOK(t, err)
	if !bytes.Equal(data, original) || bytes.Contains(data, []byte("https://")) {
		t.Fatal("expected the self-contained geometry viewer from this checkout")
	}
	for _, id := range []string{"people", "armor", "weapons", "droids"} {
		if !bytes.Contains(data, []byte(`id="`+id+`"`)) {
			t.Fatal("missing example", id)
		}
	}
	if again, err := prepareDetailViewer(root); err != nil || again != path {
		t.Fatal(again, err)
	}
	data[0] ^= 1
	testOK(t, os.WriteFile(path, data, 0600))
	if _, err := prepareDetailViewer(root); err == nil {
		t.Fatal("accepted edited viewer")
	}
	got, err := os.ReadFile(path)
	testOK(t, err)
	if !bytes.Equal(data, got) {
		t.Fatal("overwrote a changed viewer")
	}
}
