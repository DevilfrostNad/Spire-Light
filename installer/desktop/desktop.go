// Package desktop provides local Windows file pickers and per-user shortcuts.
package desktop

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

func linkPath(desktop, exe, name string) (string, error) {
	if !filepath.IsAbs(desktop) || !filepath.IsAbs(exe) || !strings.EqualFold(filepath.Ext(exe), ".exe") {
		return "", fmt.Errorf("Для ярлыка нужны полные пути к рабочему столу и приложению .exe.")
	}
	info, err := os.Stat(exe)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("Для ярлыка нужен обычный файл .exe.")
	}
	if strings.EqualFold(filepath.Ext(name), ".lnk") {
		name = name[:len(name)-4]
	}
	if name == "" || strings.TrimSpace(name) != name || strings.HasSuffix(name, ".") ||
		strings.ContainsAny(name, "<>:\"/\\|?*") || strings.IndexFunc(name, unicode.IsControl) != -1 ||
		!filepath.IsLocal(name) {
		return "", fmt.Errorf("Недопустимое имя ярлыка.")
	}
	path := filepath.Join(desktop, name+".lnk")
	if _, err := os.Lstat(path); err == nil {
		return "", fmt.Errorf("Имя на рабочем столе уже занято (%s). %w", path, fs.ErrExist)
	} else if !os.IsNotExist(err) {
		return "", err
	}
	return path, nil
}
