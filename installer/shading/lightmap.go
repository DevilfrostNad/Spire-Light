// Package shading prepares a private KJK folder with just the selected
// lighting shaders. KJK uses its embedded code for all other shaders.
package shading

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
)

const fileName = "odyssey_lightmap.wesl"

//go:embed odyssey_lightmap.wesl
var source []byte

const ambientName = "odyssey_ambient.wesl"

//go:embed odyssey_ambient.wesl
var ambient []byte

type Guards struct{ Lightmap, Room bool }

type shader struct {
	name string
	body []byte
}

// Attach is called on the final player command after stripping inherited
// KJK_* variables. A regular session can restart after the launcher exits,
// so reuse a versioned folder under User. Benchmarks and comparisons use
// their own scratch directories. Never adopt extra files or overwrite edits.
func (g Guards) Attach(cmd *exec.Cmd, base string, linked func(os.FileInfo) bool) error {
	var wanted []shader
	if g.Lightmap {
		wanted = append(wanted, shader{fileName, source})
	}
	if g.Room {
		wanted = append(wanted, shader{ambientName, ambient})
	}
	if len(wanted) == 0 {
		return nil
	}
	if st, err := os.Lstat(base); err != nil || !st.IsDir() || linked(st) || !filepath.IsAbs(base) {
		return errors.New("Недоступна папка для шейдера освещения.")
	}
	h := sha256.New()
	for _, s := range wanted {
		h.Write([]byte(s.name))
		sum := sha256.Sum256(s.body)
		h.Write(sum[:])
	}
	dir := filepath.Join(base, fmt.Sprintf("Spire-Lighting-%x", h.Sum(nil)[:10]))
	if err := os.Mkdir(dir, 0700); err == nil {
		for _, s := range wanted {
			file, err := os.OpenFile(filepath.Join(dir, s.name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if err != nil {
				return err
			}
			_, err = file.Write(s.body)
			if err = errors.Join(err, file.Close()); err != nil {
				return err
			}
		}
	} else if !os.IsExist(err) {
		return err
	}
	if !matches(dir, wanted, linked) {
		return fmt.Errorf("Папка шейдера изменена. Отключите фильтры освещения или проверьте содержимое %s.", dir)
	}
	cmd.Env = append(cmd.Env, "KJK_SHADER_DIR="+dir)
	return nil
}

func matches(dir string, wanted []shader, linked func(os.FileInfo) bool) bool {
	st, err := os.Lstat(dir)
	if err != nil || !st.IsDir() || linked(st) {
		return false
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != len(wanted) {
		return false
	}
	for _, s := range wanted {
		if !matchesSource(filepath.Join(dir, s.name), s.body, linked) {
			return false
		}
	}
	return true
}

func matchesSource(path string, source []byte, linked func(os.FileInfo) bool) bool {
	before, err := os.Lstat(path)
	if err != nil || !before.Mode().IsRegular() || linked(before) || before.Size() != int64(len(source)) {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(before, opened) {
		return false
	}
	data, err := io.ReadAll(io.LimitReader(f, int64(len(source))+1))
	return err == nil && bytes.Equal(data, source)
}
