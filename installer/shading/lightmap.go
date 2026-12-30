// Package shading prepares a private KJK shader folder containing only
// the lightmap sampler. KJK uses its embedded code for every other shader.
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

// Attach is called on the final player command after stripping inherited
// KJK_* variables. A regular session can restart after the launcher exits,
// so reuse a versioned folder under User. Benchmarks and comparisons use
// their own scratch directories. Never adopt extra files or overwrite edits.
func Attach(cmd *exec.Cmd, base string, linked func(os.FileInfo) bool) error {
	if st, err := os.Lstat(base); err != nil || !st.IsDir() || linked(st) || !filepath.IsAbs(base) {
		return errors.New("Недоступна папка для шейдера освещения.")
	}
	digest := sha256.Sum256(source)
	dir := filepath.Join(base, fmt.Sprintf("Spire-Lightmap-%x", digest[:10]))
	path := filepath.Join(dir, fileName)
	if err := os.Mkdir(dir, 0700); err == nil {
		file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		_, err = file.Write(source)
		if err = errors.Join(err, file.Close()); err != nil {
			return err
		}
	} else if !os.IsExist(err) {
		return err
	}
	if !matches(dir, path, linked) {
		return fmt.Errorf("Папка шейдера изменена. Отключите защиту стыков или проверьте содержимое %s.", dir)
	}
	cmd.Env = append(cmd.Env, "KJK_SHADER_DIR="+dir)
	return nil
}

func matches(dir, path string, linked func(os.FileInfo) bool) bool {
	st, err := os.Lstat(dir)
	if err != nil || !st.IsDir() || linked(st) {
		return false
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 1 || files[0].Name() != fileName {
		return false
	}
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
