package mods

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// KJK takes the last complete look for a module. Track the final owner
// even after the example list is full. Override and records have their own
// example budget because their precedence rules are different.
type lookScan struct {
	owners   map[string][]string
	shared   int
	examples []string
}

func (s *lookScan) add(module, id string) {
	if s.owners == nil {
		s.owners = make(map[string][]string)
	}
	ids := s.owners[module]
	if len(ids) > 0 && ids[len(ids)-1] == id {
		return
	}
	if len(ids) == 1 {
		s.shared++
		if len(s.examples) < 4 {
			s.examples = append(s.examples, module)
		}
	}
	if len(ids) == 3 {
		ids[1], ids[2] = "…", id
	} else {
		s.owners[module] = append(ids, id)
	}
}

// Check the opened directory against the original before enumerating it.
// Only direct filenames are needed. Never open a look or follow a subfolder.
func lookEntries(path string, original os.FileInfo) ([]os.DirEntry, error) {
	if linked(original) || !original.IsDir() {
		return nil, fmt.Errorf("Проверьте папку без ссылок %s.", path)
	}
	dir, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	info, err := dir.Stat()
	if err != nil {
		return nil, err
	}
	if !os.SameFile(original, info) || !info.IsDir() {
		return nil, fmt.Errorf("Папка %s изменилась во время проверки.", path)
	}
	files, err := dir.ReadDir(-1)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(files, func(a, b os.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	return files, nil
}

func (s *lookScan) read(ctx context.Context, root string, p Pack) error {
	folder := root
	var info os.FileInfo
	for _, part := range strings.Split(filepath.ToSlash(filepath.Clean(p.Path)), "/") {
		if err := ctx.Err(); err != nil {
			return err
		}
		folder = filepath.Join(folder, part)
		st, err := os.Lstat(folder)
		if err != nil {
			return err
		}
		if linked(st) || !st.IsDir() {
			return fmt.Errorf("Проверьте путь пакета %s.", p.ID)
		}
		info = st
	}
	children, err := lookEntries(folder, info)
	if err != nil {
		return err
	}
	for _, child := range children {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !strings.EqualFold(child.Name(), "looks") {
			continue
		}
		st, err := child.Info()
		if err != nil {
			return err
		}
		files, err := lookEntries(filepath.Join(folder, child.Name()), st)
		if err != nil {
			return err
		}
		for _, file := range files {
			if err := ctx.Err(); err != nil {
				return err
			}
			info, err := file.Info()
			if err != nil {
				return err
			}
			if linked(info) {
				return fmt.Errorf("В папке looks пакета %s обнаружена ссылка.", p.ID)
			}
			module, ok := strings.CutSuffix(strings.ToLower(file.Name()), ".toml")
			if ok && module != "" && info.Mode().IsRegular() && component(file.Name()) {
				s.add(module, p.ID)
			}
		}
	}
	return ctx.Err()
}

func (s *lookScan) summary() string {
	if s.shared == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "\n\nОбщих файлов в looks — %d. Для каждого модуля игра берёт файл последнего пакета целиком.", s.shared)
	for _, module := range s.examples {
		fmt.Fprintf(&b, "\n• looks/%.64s.toml · %s", module, strings.Join(s.owners[module], " → "))
	}
	if n := s.shared - len(s.examples); n > 0 {
		fmt.Fprintf(&b, "\nЕщё %d.", n)
	}
	return b.String()
}
