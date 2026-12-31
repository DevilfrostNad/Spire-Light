// Package discover reads local game locations and offers initial KJK display settings.
package discover

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type game struct {
	label, env, appID, steamDir, gogDir string
}

var first = game{"KOTOR I", "KJK_KOTOR1", "32370", "swkotor", "Star Wars - KotOR"}
var second = game{"KOTOR II", "KJK_KOTOR2", "208580", "Knights of the Old Republic II", "Star Wars - KotOR2"}

// Detect returns the roots for KJK_KOTOR1 and KJK_KOTOR2. An empty field
// means that the user should pick the game's directory manually.
func Detect() (k1, k2 string) {
	libraries := steamLibraries(steamRoots())
	return locate(first, libraries, gogRoots()), locate(second, libraries, gogRoots())
}

// Validate mirrors KJK v0.26.1's Windows install_at checks in vfs/src/discover.rs.
// The engine reads the data archives. Detection only needs directory entries.
func Validate(k1, k2 string) error {
	_, err := K1DataRoot(k1, k2)
	return err
}

// K1DataRoot validates both game folders and returns the first complete
// K1 data directory KJK would use. Keep the installation root for launch.
func K1DataRoot(k1, k2 string) (string, error) {
	dir, err := probe(first, k1)
	if err != nil {
		return "", err
	}
	if err = check(second, k2); err != nil {
		return "", err
	}
	return dir, nil
}

func check(want game, root string) error {
	_, err := probe(want, root)
	return err
}

func probe(want game, root string) (string, error) {
	if !filepath.IsAbs(root) {
		return "", fmt.Errorf("Укажите полный путь к папке %s.", want.label)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return "", fmt.Errorf("Не удалось открыть папку %s. %w", want.label, err)
	}
	top := names(entries)
	dir, data := root, top
	if !hasData(data) {
		for _, name := range []string{"gamedata", "steamassets"} {
			if sub := top[name]; sub != nil && sub.IsDir() {
				files, err := os.ReadDir(filepath.Join(root, sub.Name()))
				if err == nil {
					data = names(files)
					if hasData(data) {
						dir = filepath.Join(root, sub.Name())
						break
					}
				}
			}
		}
		if !hasData(data) {
			return "", fmt.Errorf("В папке %s не найден полный набор данных. Нужны chitin.key, dialog.tlk и каталог modules.", want.label)
		}
	}
	found := first
	if top.file("swkotor2.exe") || (!top.file("swkotor.exe") && data.dir("streamvoice")) {
		found = second
	}
	if found != want {
		return "", fmt.Errorf("Для %s выбрана папка другой игры (%s).", want.label, found.label)
	}
	return dir, nil
}

type listing map[string]os.DirEntry

func names(entries []os.DirEntry) listing {
	result := make(listing, len(entries))
	for _, entry := range entries {
		result[strings.ToLower(entry.Name())] = entry
	}
	return result
}

func (d listing) file(name string) bool { return d[name] != nil && d[name].Type().IsRegular() }
func (d listing) dir(name string) bool  { return d[name] != nil && d[name].IsDir() }

func hasData(d listing) bool {
	return d.file("chitin.key") && d.file("dialog.tlk") && d.dir("modules")
}

func locate(want game, libraries, gog []string) string {
	if root := strings.TrimSpace(os.Getenv(want.env)); root != "" {
		// Like KJK, never silently replace an explicit but broken path.
		if check(want, root) == nil {
			return filepath.Clean(root)
		}
		return ""
	}
	for _, library := range libraries {
		apps := filepath.Join(library, "steamapps")
		folders := []string{want.steamDir}
		// Steam's install directory may differ from its current default.
		vdfFields(filepath.Join(apps, "appmanifest_"+want.appID+".acf"), func(depth int, key, value string) {
			if depth == 1 && key == "installdir" && filepath.IsLocal(value) &&
				!strings.ContainsAny(value, "/\\:") && value != "." && value != want.steamDir {
				folders = append(folders, value)
			}
		})
		for _, name := range folders {
			root := filepath.Join(apps, "common", name)
			if check(want, root) == nil {
				return root
			}
		}
	}
	for _, dir := range gog {
		root := filepath.Join(dir, want.gogDir)
		if check(want, root) == nil {
			return root
		}
	}
	return ""
}

func steamLibraries(roots []string) []string {
	var libraries []string
	seen := map[string]bool{}
	add := func(path string) {
		path = filepath.Clean(path)
		key := strings.ToLower(path)
		if !filepath.IsAbs(path) || strings.HasPrefix(filepath.VolumeName(path), `\\`) || seen[key] {
			return
		}
		seen[key] = true
		libraries = append(libraries, path)
	}
	for _, root := range roots {
		if !filepath.IsAbs(root) || strings.HasPrefix(filepath.VolumeName(root), `\\`) {
			continue
		}
		add(root)
		for _, folder := range []string{"steamapps", "config"} {
			vdfFields(filepath.Join(root, folder, "libraryfolders.vdf"), func(depth int, key, value string) {
				if (depth == 2 && key == "path") || (depth == 1 && libraryIndex.MatchString(key)) {
					add(value)
				}
			})
		}
	}
	return libraries
}

// Steam's text KeyValues format uses quoted pairs and nested braces. Skip
// comments and keep escaped backslashes intact until the string is complete.
var libraryIndex = regexp.MustCompile(`^[0-9]+$`)
var vdfToken = regexp.MustCompile(`//[^\r\n]*|"([^"\\]|\\.)*"|[{}]`)
var unescape = strings.NewReplacer(`\\`, `\`, `\"`, `"`)

func vdfFields(path string, visit func(int, string, string)) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	const maxBytes = 4 << 20
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() > maxBytes {
		return
	}
	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil || len(data) > maxBytes {
		return
	}
	depth, key := 0, ""
	text := string(data)
	for {
		loc := vdfToken.FindStringIndex(text)
		if loc == nil {
			return
		}
		token := text[loc[0]:loc[1]]
		text = text[loc[1]:]
		switch token[0] {
		case '{':
			depth++
			key = ""
		case '}':
			depth--
			if depth < 0 {
				return
			}
			key = ""
		case '"':
			value := unescape.Replace(token[1 : len(token)-1])
			if key == "" {
				key = strings.ToLower(value)
			} else {
				visit(depth, key, value)
				key = ""
			}
		}
	}
}
