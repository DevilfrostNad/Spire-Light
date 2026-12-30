package main

import (
	"bytes"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
)

//go:embed mask-editor.html
var maskEditor []byte

func prepareMaskEditor(root string) (string, error) {
	return prepareLocalPage(root, "Masks", maskEditor)
}

func prepareDetailViewer(root string) (string, error) {
	data, err := resources.ReadFile("assets/detail.html")
	if err != nil || len(data) == 0 {
		return "", fmt.Errorf("В этой сборке нет учебного 3D-примера.")
	}
	return prepareLocalPage(root, "Detail", data)
}

// Keep the tools independent of saves, profiles and the game's own files.
// Never launch a modified local page or overwrite an unrelated file.
func prepareLocalPage(root, name string, data []byte) (string, error) {
	rel := "User/Tools/Spire-Light-" + name + "-" + version + ".html"
	if err := plain(root, rel); err != nil {
		return "", err
	}
	target := filepath.Join(root, rel)
	if st, err := os.Lstat(target); err == nil {
		if st.Mode().IsRegular() && st.Size() == int64(len(data)) {
			b, err := os.ReadFile(target)
			if err == nil && bytes.Equal(b, data) {
				return target, nil
			}
		}
		return "", fmt.Errorf("Файл изменён. Переместите его из User\\Tools и повторите. %s", target)
	} else if !os.IsNotExist(err) {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		return "", err
	}
	if err := writeNew(target, bytes.NewReader(data), uint64(len(data))); err != nil {
		return "", err
	}
	return target, nil
}
