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

// Keep the editor independent of saves, profiles and the game's own files.
// Never launch a modified local page or overwrite an unrelated file.
func prepareMaskEditor(root string) (string, error) {
	const rel = "User/Tools/Spire-Light-Masks-" + version + ".html"
	if err := plain(root, rel); err != nil {
		return "", err
	}
	target := filepath.Join(root, rel)
	if st, err := os.Lstat(target); err == nil {
		if st.Mode().IsRegular() && st.Size() == int64(len(maskEditor)) {
			b, err := os.ReadFile(target)
			if err == nil && bytes.Equal(b, maskEditor) {
				return target, nil
			}
		}
		return "", fmt.Errorf("Файл редактора изменён. Переместите его из User\\Tools и повторите. %s", target)
	} else if !os.IsNotExist(err) {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		return "", err
	}
	if err := writeNew(target, bytes.NewReader(maskEditor), uint64(len(maskEditor))); err != nil {
		return "", err
	}
	return target, nil
}
