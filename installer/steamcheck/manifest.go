package steamcheck

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"text/scanner"
)

// Local accepts only the game's own steamapps/common/<installdir> or a
// SteamAssets/GameData subdirectory selected in KJK. Never search another
// library for a manifest with the right ID but the wrong installation.
func Local(root string, appID int) Result {
	if (appID != K1 && appID != K2) || !filepath.IsAbs(root) || strings.HasPrefix(filepath.VolumeName(root), `\\`) {
		return Result{}
	}
	root = filepath.Clean(root)
	if !ordinary(root, true) {
		return Result{}
	}
	if strings.EqualFold(filepath.Base(root), "SteamAssets") || strings.EqualFold(filepath.Base(root), "GameData") {
		root = filepath.Dir(root)
		if !ordinary(root, true) {
			return Result{}
		}
	}
	common := filepath.Dir(root)
	apps := filepath.Dir(common)
	if !strings.EqualFold(filepath.Base(common), "common") || !strings.EqualFold(filepath.Base(apps), "steamapps") || !ordinary(common, true) || !ordinary(apps, true) {
		return Result{}
	}
	id := strconv.Itoa(appID)
	path := filepath.Join(apps, "appmanifest_"+id+".acf")
	if !ordinary(path, false) {
		return Result{}
	}
	f, err := os.Open(path)
	if err != nil {
		return Result{}
	}
	defer f.Close()
	const limit = 1 << 20
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(raw) > limit {
		return Result{}
	}
	state := appState(raw)
	folder := state["installdir"].text
	if state["appid"].text != id || !strings.EqualFold(folder, filepath.Base(root)) || !filepath.IsLocal(folder) || strings.ContainsAny(folder, `/\:`) || strings.HasSuffix(folder, ".") || strings.HasSuffix(folder, " ") {
		return Result{}
	}
	// On case-sensitive filesystems even matching case-folded names can
	// designate two different directories. Check their actual identity.
	selected, err := os.Stat(root)
	if err != nil {
		return Result{}
	}
	expected, err := os.Stat(filepath.Join(common, folder))
	if err != nil || !os.SameFile(selected, expected) {
		return Result{}
	}

	flags, err := strconv.ParseUint(state["stateflags"].text, 10, 32)
	const removed = 1 | 2048                    // Uninstalled, Uninstalling
	const update = 2 | 8 | 256 | 512 | 1024     // Required, Queued, Running, Paused, Started
	const writing = 1048576 | 2097152 | 4194304 // Downloading, Staging, Committing
	if err != nil || flags == 0 || flags&removed != 0 {
		return Result{}
	}
	r := Result{Steam: true, Build: buildID(state["buildid"].text), Target: buildID(state["targetbuildid"].text), Branch: "public", Pending: flags&(update|writing) != 0}
	// UserConfig may name a requested beta while MountedConfig still names
	// the old one. Never compare a non-public or transitioning branch to public.
	for _, table := range []object{state, state["userconfig"].children, state["mountedconfig"].children} {
		for _, key := range []string{"betakey", "branch"} {
			if s := table[key].text; s != "" && !strings.EqualFold(s, "public") {
				r.Branch = s
			}
		}
	}
	return r
}

func ordinary(path string, dir bool) bool {
	st, err := os.Lstat(path)
	if err != nil || st.Mode()&os.ModeSymlink != 0 {
		return false
	}
	if dir {
		return st.IsDir()
	}
	return st.Mode().IsRegular()
}

// ACF is nested, quoted text KeyValues. Match only AppState's own fields;
// a depot can have keys of the same name. Reject truncated or ambiguous files
// instead of reporting data while the Steam client is rewriting a manifest.
type object map[string]field
type field struct {
	text     string
	children object
}

func appState(raw []byte) object {
	var s scanner.Scanner
	s.Init(bytes.NewReader(raw))
	s.Mode = scanner.ScanStrings | scanner.ScanComments | scanner.SkipComments
	s.Error = func(*scanner.Scanner, string) {}
	if s.Scan() != scanner.String || !strings.EqualFold(s.TokenText(), `"AppState"`) || s.Scan() != '{' {
		return nil
	}
	result := readTable(&s, 0)
	if s.Scan() != scanner.EOF || s.ErrorCount != 0 {
		return nil
	}
	return result
}
func readTable(s *scanner.Scanner, depth int) object {
	if depth > 16 {
		return nil
	}
	table := object{}
	for {
		switch s.Scan() {
		case '}':
			return table
		case scanner.String:
		default:
			return nil
		}
		key, err := strconv.Unquote(s.TokenText())
		if err != nil || key == "" {
			return nil
		}
		key = strings.ToLower(key)
		if _, ok := table[key]; ok {
			return nil
		}
		var value field
		switch s.Scan() {
		case '{':
			value.children = readTable(s, depth+1)
			if value.children == nil {
				return nil
			}
		case scanner.String:
			value.text, err = strconv.Unquote(s.TokenText())
			if err != nil {
				return nil
			}
		default:
			return nil
		}
		table[key] = value
	}
}
