package characters

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const (
	maxFile    = 256 << 20
	maxTotal   = 6 << 30
	maxEntries = 100_000
)

type entry struct {
	source, family, parent string
	size                   int64
	open                   func() (io.ReadCloser, error)
	shape                  textureShape
}

func regular(info os.FileInfo) bool {
	return info.Mode().IsRegular() && !reparse(info)
}

// Pin a directory input to the file seen during discovery. Recheck before
// reading and reject replacements or links even if the length is unchanged.
func openChecked(file string, original os.FileInfo) (*os.File, error) {
	before, err := os.Lstat(file)
	if err != nil {
		return nil, err
	}
	if !regular(before) || !os.SameFile(original, before) {
		return nil, errors.New("Исходный файл был заменён.")
	}
	stream, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	after, err := stream.Stat()
	if err != nil || !regular(after) || !os.SameFile(original, after) || after.Size() != original.Size() {
		stream.Close()
		return nil, errors.New("Исходный файл изменился во время проверки.")
	}
	return stream, nil
}

func (inv inventory) add(key, raw string, size uint64, encrypted bool, open func() (io.ReadCloser, error)) error {
	// Never use a source path for writing. Only the canonical basename
	// accepted by one of the K1 resource rules will be used in Override.
	raw = strings.ReplaceAll(raw, "\\", "/")
	i := strings.LastIndexByte(raw, '/')
	parent, name := "", raw
	if i >= 0 {
		parent, name = raw[:i], raw[i+1:]
	}
	if key == "gear" {
		// Unicode case conversion must not turn a different basename into
		// an ASCII K1 resource, e.g. a Kelvin sign into the K in HK47.
		for i := 0; i < len(name); i++ {
			if name[i] >= 128 {
				return nil
			}
		}
	}
	parent, name = strings.ToLower(parent), strings.ToLower(name)
	group := classify(key, parent, name)
	if group == "" {
		return nil
	}
	if size == 0 || size > maxFile {
		return fmt.Errorf("Пустой или слишком большой файл %s.", name)
	}
	if encrypted {
		return fmt.Errorf("Зашифрованный файл %s. Выберите распакованную папку.", name)
	}
	if inv[group] == nil {
		inv[group] = map[string]entries{}
	}
	if inv[group][key] == nil {
		inv[group][key] = entries{}
	}
	files := inv[group][key]
	if files[name] != nil {
		return fmt.Errorf("Несколько вариантов %s. Выберите подпапку одного варианта.", name)
	}
	files[name] = &entry{source: key, family: group, parent: parent, size: int64(size), open: open}
	return nil
}

type visitFile func(raw string, size uint64, encrypted bool, open func() (io.ReadCloser, error)) error

func scanFolder(root string, visit visitFile) error {
	count := 0
	return filepath.WalkDir(root, func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		count++
		if count > maxEntries+1 {
			return errors.New("Слишком много файлов. Выберите папку одного мода.")
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 || reparse(info) || (!info.IsDir() && !regular(info)) {
			return errors.New("Папка источника содержит ссылку или специальный файл.")
		}
		if info.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, file)
		if err != nil {
			return err
		}
		return visit(rel, uint64(info.Size()), false, func() (io.ReadCloser, error) { return openChecked(file, info) })
	})
}

func scanZIP(reader io.ReaderAt, size int64, visit visitFile) error {
	z, err := zip.NewReader(reader, size)
	if err != nil {
		return fmt.Errorf("Не удалось прочитать ZIP. %w", err)
	}
	if len(z.File) > maxEntries {
		return errors.New("Слишком много записей в ZIP. Выберите папку одного мода.")
	}
	for _, item := range z.File {
		raw := strings.ReplaceAll(item.Name, "\\", "/")
		mode := item.Mode()
		link := mode&os.ModeSymlink != 0 || (item.ExternalAttrs>>16)&0170000 == 0120000
		if strings.HasPrefix(raw, "/") || strings.ContainsAny(raw, ":\x00") ||
			strings.Contains("/"+raw+"/", "/../") || link ||
			(!mode.IsDir() && !mode.IsRegular()) {
			return errors.New("ZIP содержит ссылку, специальный файл или небезопасный путь.")
		}
		if mode.IsDir() {
			continue
		}
		if err := visit(raw, item.UncompressedSize64, item.Flags&1 != 0, item.Open); err != nil {
			return err
		}
	}
	return nil
}

// Group only identical absolute paths. Case folding could merge different
// inputs, and resolving links here would bypass the checks on the chosen root.
func (inv inventory) scanInputs(inputs map[string]string, out string, hold *[]*os.File, progress func(string)) error {
	var paths []string
	groups := map[string][]Source{}
	for _, src := range Sources {
		file, ok := inputs[src.Key]
		if !ok {
			continue
		}
		if strings.TrimSpace(file) == "" {
			return fmt.Errorf("%s — Выберите папку или архив ZIP.", src.Label)
		}
		abs, err := filepath.Abs(file)
		if err != nil {
			return fmt.Errorf("%s — %w", src.Label, err)
		}
		if groups[abs] == nil {
			paths = append(paths, abs)
		}
		groups[abs] = append(groups[abs], src)
	}
	for _, abs := range paths {
		sources := groups[abs]
		label := sources[0].Label
		if len(sources) > 1 {
			label = fmt.Sprintf("Группы из одного источника (%d)", len(sources))
		}
		progress(label + " · проверка")
		if err := inv.scan(sources, abs, out, hold); err != nil {
			return fmt.Errorf("%s — %w", label, err)
		}
		for _, src := range sources {
			if !inv.hasSource(src.Key) {
				return fmt.Errorf("%s — Нет поддерживаемых файлов для KOTOR I.", src.Label)
			}
		}
	}
	return nil
}

func (inv inventory) hasSource(key string) bool {
	for _, providers := range inv {
		if len(providers[key]) != 0 {
			return true
		}
	}
	return false
}

func (inv inventory) scan(sources []Source, abs, out string, hold *[]*os.File) error {
	// scanInputs already names single-source inputs in its error message.
	forSource := func(src Source, err error) error {
		if len(sources) == 1 {
			return err
		}
		return fmt.Errorf("%s — %w", src.Label, err)
	}
	info, err := os.Lstat(abs)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || reparse(info) {
		return errors.New("Выберите источник без ссылок.")
	}
	// Member names are relative and omit the selected folder or ZIP.
	label := strings.ToLower(filepath.Base(abs))
	if !info.IsDir() {
		label = strings.TrimSuffix(label, ".zip")
	}
	for _, src := range sources {
		if !allowedParent(src.Key, label) {
			return forSource(src, errors.New("Выберите папку или ZIP с одним вариантом для KOTOR I."))
		}
	}
	// Each selection keeps its own folder exclusions, resource allowlist
	// and precedence. Only the winning entries will open their streams.
	visit := func(raw string, size uint64, encrypted bool, open func() (io.ReadCloser, error)) error {
		for _, src := range sources {
			if err := inv.add(src.Key, raw, size, encrypted, open); err != nil {
				return forSource(src, err)
			}
		}
		return nil
	}
	if info.IsDir() {
		root, err := filepath.EvalSymlinks(abs)
		if err != nil {
			return err
		}
		// A direct Override selection omits the game's folder from every
		// relative member. Higher ancestors may hold both K1 and K2 packs.
		if strings.EqualFold(strings.TrimSpace(filepath.Base(root)), "override") {
			parent := strings.ToLower(filepath.Base(filepath.Dir(root)))
			for _, src := range sources {
				if !allowedParent(src.Key, parent) {
					return forSource(src, errors.New("Выберите папку Override из комплекта для KOTOR I."))
				}
			}
		}
		if rel, err := filepath.Rel(root, out); err == nil && filepath.IsLocal(rel) {
			return errors.New("Папка установки должна быть вне папки с исходными файлами мода.")
		}
		return scanFolder(root, visit)
	}
	if !regular(info) || !strings.EqualFold(filepath.Ext(abs), ".zip") {
		return errors.New("Выберите папку или ZIP. Архивы 7z и RAR сначала распакуйте.")
	}
	z, err := openChecked(abs, info)
	if err != nil {
		return err
	}
	*hold = append(*hold, z)
	return scanZIP(z, info.Size(), visit)
}
