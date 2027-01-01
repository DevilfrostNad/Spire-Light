package mods

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	maxFiles    = 32768
	maxFile     = 512 << 20
	maxTotal    = 4 << 30
	maxManifest = 128 << 10
)

type part struct {
	name         string
	size         int64
	open         func() (io.ReadCloser, error)
	pinnedSHA256 string
}

// Apply Win32 component restrictions even when tests run on Linux. No drive
// letters, streams, absolute names, reserved devices or aliases via dot/space.
func component(s string) bool {
	if s == "" || len(s) > 255 || !utf8.ValidString(s) || strings.ContainsAny(s, "<>:/\\|?*\"") ||
		strings.HasSuffix(s, ".") || strings.HasSuffix(s, " ") || strings.IndexFunc(s, unicode.IsControl) != -1 || !filepath.IsLocal(s) {
		return false
	}
	stem, _, _ := strings.Cut(strings.ToLower(s), ".")
	stem = strings.TrimRight(stem, " ")
	switch stem {
	case "nul", "con", "aux", "prn", "conin$", "conout$":
		return false
	}
	if len(stem) == 4 && (strings.HasPrefix(stem, "com") || strings.HasPrefix(stem, "lpt")) && stem[3] >= '0' && stem[3] <= '9' {
		return false
	}
	return true
}

func safeName(s string) bool {
	if len(s) > 768 || strings.Count(s, "/") > 15 {
		return false
	}
	for _, field := range strings.Split(s, "/") {
		if !component(field) {
			return false
		}
	}
	return true
}

// Only data files that KJK reads as such. Deliberately omit containers
// (.mod, .rim, .erf), which can carry scripts, and installer/patcher trees.
func allowed(name string) bool {
	dir, base, _ := strings.Cut(name, "/")
	if strings.Contains(base, "/") {
		return false
	}
	switch dir {
	case "override":
		switch path.Ext(base) {
		case ".tga", ".tpc", ".txi", ".mdl", ".mdx", ".2da", ".gui", ".wok", ".dwk", ".pwk", ".lyt", ".vis", ".lip", ".pth", ".ssf", ".wav":
			return true
		}
	case "ui":
		return base == "tokens.json" || strings.HasSuffix(base, ".toml")
	case "textures":
		return strings.HasSuffix(base, ".png") || strings.HasSuffix(base, ".txi")
	case "models":
		return strings.HasSuffix(base, ".glb") || strings.HasSuffix(base, ".kjkmdl.toml")
	case "looks", "areas", "maps", "rules", "styles", "powers", "text":
		return strings.HasSuffix(base, ".toml")
	case "records":
		return strings.HasSuffix(base, ".rec.toml")
	case "lighting":
		return base == "kinds.toml"
	}
	return false
}

func documentation(name string) bool {
	if strings.Contains(name, "/") {
		return false
	}
	if name == "license" || name == "readme" || name == "credits" || name == "spire-manifest.json" {
		return true
	}
	switch path.Ext(name) {
	case ".txt", ".md", ".png", ".jpg", ".jpeg":
		return true
	}
	return false
}

func localFile(file string, original fs.FileInfo) (io.ReadCloser, error) {
	st, err := os.Lstat(file)
	if err != nil {
		return nil, err
	}
	if linked(st) || !st.Mode().IsRegular() || !os.SameFile(st, original) {
		return nil, errors.New("Файл источника изменился во время импорта.")
	}
	return os.Open(file)
}

func scan(source string, zipFile *zip.ReadCloser, verify bool, nx *nexusImport) ([]part, error) {
	var parts []part
	var total int64
	var prefix string
	var manifest bool
	dirs := map[string]bool{}
	count := 0
	add := func(file part, folder bool) error {
		count++
		if count > maxFiles {
			return fmt.Errorf("Слишком много файлов и папок, разрешено до %d.", maxFiles)
		}
		if !safeName(file.name) {
			return errors.New("Обнаружен небезопасный путь в моде.")
		}
		if folder {
			dirs[file.name] = true
			return nil
		}
		if file.size < 0 || file.size > maxFile || total+file.size > maxTotal {
			return errors.New("Превышен лимит 512 МиБ на файл или 4 ГиБ на мод.")
		}
		total += file.size
		if strings.EqualFold(path.Base(file.name), "mod.toml") {
			if manifest {
				return errors.New("В источнике несколько mod.toml. Выберите один мод.")
			}
			if file.size > maxManifest {
				return errors.New("Слишком большой mod.toml.")
			}
			prefix = file.name[:len(file.name)-len("mod.toml")]
			manifest = true
		}
		parts = append(parts, file)
		return nil
	}
	if zipFile != nil {
		for _, f := range zipFile.File {
			folder := f.FileInfo().IsDir()
			if f.Flags&1 != 0 || f.Mode()&os.ModeSymlink != 0 || (!folder && !f.Mode().IsRegular()) || f.UncompressedSize64 > maxFile || f.NonUTF8 {
				return nil, errors.New("Нужен обычный ZIP с именами UTF-8 без ссылок, шифрования и файлов крупнее 512 МиБ.")
			}
			name := strings.ReplaceAll(f.Name, "\\", "/")
			if folder {
				name = strings.TrimSuffix(name, "/")
			}
			if err := add(part{name: name, size: int64(f.UncompressedSize64), open: f.Open}, folder); err != nil {
				return nil, err
			}
		}
	} else {
		err := filepath.WalkDir(source, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			st, err := d.Info()
			if err != nil {
				return err
			}
			if linked(st) || (!st.IsDir() && !st.Mode().IsRegular()) {
				return errors.New("В папке мода есть ссылка или нестандартный файл.")
			}
			if p == source {
				return nil
			}
			rel, err := filepath.Rel(source, p)
			if err != nil {
				return err
			}
			return add(part{name: filepath.ToSlash(rel), size: st.Size(), open: func() (io.ReadCloser, error) { return localFile(p, st) }}, st.IsDir())
		})
		if err != nil {
			return nil, err
		}
	}
	if nx != nil {
		return nx.convert(parts)
	}
	if !manifest && !verify && zipFile != nil {
		var err error
		parts, err = cockpitZIP(parts, dirs, total)
		if err != nil {
			return nil, err
		}
	} else if !manifest {
		if verify || len(dirs) != 0 {
			return nil, errors.New("Не найден mod.toml. Выберите папку или ZIP одного мода KJK для KOTOR I.")
		}
		var err error
		parts, err = textureFolder(parts, textureSets[:])
		if err != nil {
			return nil, err
		}
	}
	if verify && prefix != "" {
		return nil, errors.New("Изменилось расположение mod.toml.")
	}
	seen := map[string]bool{}
	folders := map[string]string{}
	var assets bool
	for i, part := range parts {
		if !strings.HasPrefix(part.name, prefix) {
			return nil, errors.New("Есть файлы вне каталога мода. Выберите папку с mod.toml.")
		}
		name := strings.TrimPrefix(part.name, prefix)
		lower := strings.ToLower(name)
		if seen[lower] {
			return nil, fmt.Errorf("Повтор имени файла %s.", name)
		}
		seen[lower] = true
		if allowed(lower) {
			// A ZIP may spell one folder in two ways. On Windows this
			// changes the spelling we hash when we read the tree back.
			folder, key := path.Dir(name), path.Dir(lower)
			if first, ok := folders[key]; ok && folder != first {
				return nil, fmt.Errorf("У папок %s и %s различается только регистр.", folder, first)
			}
			folders[key] = folder
			assets = true
		} else if lower != "mod.toml" && !documentation(lower) {
			return nil, fmt.Errorf("Файл %s не поддерживается. Принимаются только моды K1 с данными, без кода и установщиков.", name)
		}
		if lower == "mod.toml" {
			name = "mod.toml"
		}
		parts[i].name = name
		if verify {
			delete(dirs, path.Dir(name))
		}
	}
	if verify && len(dirs) > 0 {
		return nil, errors.New("Обнаружены посторонние папки в локальной копии.")
	}
	if !assets {
		return nil, errors.New("В моде нет поддерживаемых файлов данных.")
	}
	sort.Slice(parts, func(i, j int) bool { return parts[i].name < parts[j].name })
	return parts, nil
}

func (p part) transfer(dest string, digest io.Writer, meta *bytes.Buffer, buf []byte) error {
	source, err := p.open()
	if err != nil {
		return err
	}
	defer source.Close()
	fmt.Fprintf(digest, "%s\x00%d\x00", p.name, p.size)
	writers := []io.Writer{digest}
	var checksum hash.Hash
	if p.pinnedSHA256 != "" {
		checksum = sha256.New()
		writers = append(writers, checksum)
	}
	if p.name == "mod.toml" {
		writers = append(writers, meta)
	}
	var out *os.File
	if dest != "" {
		target := filepath.Join(dest, filepath.FromSlash(p.name))
		if err = os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}
		out, err = os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
		if err != nil {
			return err
		}
		writers = append(writers, out)
	}
	n, err := io.CopyBuffer(io.MultiWriter(writers...), io.LimitReader(source, p.size+1), buf)
	if out != nil {
		err = errors.Join(err, out.Close())
	}
	if err != nil {
		return err
	}
	if n != p.size {
		return fmt.Errorf("Неверный размер %s.", p.name)
	}
	if checksum != nil && hex.EncodeToString(checksum.Sum(nil)) != p.pinnedSHA256 {
		return fmt.Errorf("Не совпадает SHA-256 файла %s. Выберите исходный набор без изменений.", p.name)
	}
	return nil
}

// An empty destination means verify the exact installed tree without copying.
func pack(source, dest string) (installed, error) {
	return packWith(source, dest, nil)
}

func packWith(source, dest string, nx *nexusImport) (installed, error) {
	var item installed
	source = filepath.Clean(source)
	st, err := os.Lstat(source)
	if err != nil {
		return item, err
	}
	if linked(st) {
		return item, errors.New("Укажите источник без ссылок.")
	}
	var archive *zip.ReadCloser
	if !st.IsDir() {
		if dest == "" || !st.Mode().IsRegular() || !strings.EqualFold(filepath.Ext(source), ".zip") {
			return item, errors.New("Выберите папку мода или ZIP.")
		}
		archive, err = zip.OpenReader(source)
		if archive != nil {
			defer archive.Close()
		}
		if err != nil {
			return item, err
		}
	}
	parts, err := scan(source, archive, dest == "", nx)
	if err != nil {
		return item, err
	}
	digest := sha256.New()
	buf := make([]byte, 128<<10)
	var meta bytes.Buffer
	for i, p := range parts {
		if nx != nil {
			if err = nx.tick(i, len(parts)); err != nil {
				return item, err
			}
		}
		if err = p.transfer(dest, digest, &meta, buf); err != nil {
			return item, err
		}
	}
	item.Entry, err = metadata(meta.Bytes())
	item.Digest = hex.EncodeToString(digest.Sum(nil))
	if err == nil {
		err = item.checkCockpit()
	}
	return item, err
}
