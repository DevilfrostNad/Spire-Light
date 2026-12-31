package mods

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Keep the advisory scan bounded even for a hand-edited profile. Reject
// entire files outside the subset below instead of guessing at their keys.
const (
	maxRecordSize  = 512 << 10
	recordBudget   = 8 << 20
	maxRecordCells = 32768
)

type cell struct{ table, row, field string }

var cellToken = regexp.MustCompile("^[A-Za-z0-9_-]{1,64}$")

func cellValue(s string) bool {
	if s == "true" || s == "false" {
		return true
	}
	if _, rest, ok := takeString(s); ok && rest == "" {
		return true
	}
	n, err := strconv.ParseInt(s, 10, 64)
	return err == nil && strconv.FormatInt(n, 10) == s
}

// A single record with [fields], or a sequence of [[records]] with
// [records.fields]. This is a name scan, not a TOML validator or resolver.
func recordCells(data []byte) ([]cell, bool) {
	if !utf8.Valid(data) {
		return nil, false
	}
	var out []cell
	var table, row string
	var fields map[string]bool
	array, deletedSet := false, false
	for text := strings.TrimPrefix(string(data), "\ufeff"); text != ""; {
		var line string
		line, text, _ = strings.Cut(text, "\n")
		line = withoutComment(line)
		if line == "" {
			continue
		}
		if line == "[[records]]" {
			if (!array && (table != "" || deletedSet)) || (array && len(fields) == 0) {
				return nil, false
			}
			array, deletedSet, table, row, fields = true, false, "", "", nil
			continue
		}
		if line == "[fields]" || line == "[records.fields]" {
			if array != (line == "[records.fields]") || table == "" || fields != nil {
				return nil, false
			}
			fields = map[string]bool{}
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			return nil, false
		}
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if fields == nil {
			if key == "deleted" && value == "false" && !deletedSet {
				deletedSet = true
				continue
			}
			if key != "record" || table != "" {
				return nil, false
			}
			id, tail, ok := takeString(value)
			if !ok || tail != "" {
				return nil, false
			}
			path, ok := strings.CutPrefix(strings.TrimSpace(id), "k1:2da/")
			t, r, found := strings.Cut(path, "/")
			if !ok || !found || !cellToken.MatchString(t) || !cellToken.MatchString(r) {
				return nil, false
			}
			table, row = strings.ToLower(t), strings.ToLower(r)
			continue
		}
		if !cellToken.MatchString(key) || !cellValue(value) {
			return nil, false
		}
		key = strings.ToLower(key)
		if fields[key] || len(out) >= maxRecordCells {
			return nil, false
		}
		fields[key] = true
		out = append(out, cell{table, row, key})
	}
	if len(fields) == 0 {
		return nil, false
	}
	return out, true
}

type recordScan struct {
	bytes, cells, files, skipped int
}

func (s *recordScan) read(ctx context.Context, folder string, visit func(cell)) error {
	children, err := os.ReadDir(folder)
	if err != nil {
		return err
	}
	for _, child := range children {
		if !strings.EqualFold(child.Name(), "records") {
			continue
		}
		dir := filepath.Join(folder, child.Name())
		st, err := os.Lstat(dir)
		if err != nil {
			return err
		}
		if linked(st) || !st.IsDir() {
			return fmt.Errorf("Проверьте папку records в %s.", folder)
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := s.file(dir, entry.Name(), visit); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *recordScan) file(dir, name string, visit func(cell)) error {
	path := filepath.Join(dir, name)
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if linked(info) {
		return fmt.Errorf("Обнаружена ссылка в %s.", dir)
	}
	if !info.Mode().IsRegular() || !strings.HasSuffix(strings.ToLower(name), ".rec.toml") {
		s.skipped++
		return nil
	}
	s.files++
	if s.files > maxFiles || info.Size() > maxRecordSize || info.Size() > int64(recordBudget-s.bytes) {
		s.skipped++
		return nil
	}
	f, err := localFile(path, info)
	if err != nil {
		return err
	}
	data, err := io.ReadAll(io.LimitReader(f, info.Size()+1))
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if int64(len(data)) != info.Size() {
		return fmt.Errorf("Файл в %s изменился во время проверки.", dir)
	}
	s.bytes += len(data)
	cells, ok := recordCells(data)
	if !ok || len(cells) > maxRecordCells-s.cells {
		s.skipped++
		return nil
	}
	s.cells += len(cells)
	for _, c := range cells {
		visit(c)
	}
	return nil
}
