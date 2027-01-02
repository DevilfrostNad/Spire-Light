package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"spirelight/characters"
	"spirelight/desktop"
	"spirelight/discover"
)

const product = "spire-light-k1"
const modelDir = "App/Mods/spire-light-characters"

type installer struct {
	root, self string
	data       payload
	inspect    func(string, installation) error
	report     func(int, string)
}

func realDir(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if reparse(info) || !info.IsDir() {
		return fmt.Errorf("Требуется обычная папка. %s", path)
	}
	return nil
}

func plain(root, sub string) error {
	path := root
	for _, part := range strings.Split(sub, "/") {
		path = filepath.Join(path, part)
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if reparse(info) {
			return fmt.Errorf("Обнаружена ссылка внутри установки. %s", path)
		}
	}
	return nil
}

func readRecord(root string) (installation, error) {
	var i installation
	if err := realDir(root); err != nil {
		return i, err
	}
	if err := plain(root, recordPath); err != nil {
		return i, err
	}
	data, err := os.ReadFile(filepath.Join(root, recordPath))
	if err != nil {
		return i, err
	}
	if json.Unmarshal(data, &i) != nil || i.Product != product || len(i.PlayerSHA) != 64 || len(i.Files) == 0 {
		return installation{}, fmt.Errorf("Не удалось определить состав установки. Папка сохранена.")
	}
	return i, nil
}

func checkProfile(root string, i installation) error {
	if err := plain(root, profilePath); err != nil {
		return err
	}
	data, err := os.ReadFile(filepath.Join(root, profilePath))
	if err != nil || string(data) != i.profile() {
		return fmt.Errorf("Профиль Spire Light изменён или отсутствует. Сохраните изменения отдельно перед переустановкой.")
	}
	return nil
}

// Inventory covers only the managed application. Settings, screenshots and
// saves are kept outside App. Unknown or modified files prevent bulk removal.
func inventory(dir string) (map[string]string, error) {
	files := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if reparse(info) {
			return fmt.Errorf("Обнаружена ссылка. %s", path)
		}
		if d.IsDir() {
			return nil
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("Посторонний объект. %s", path)
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		if rel == "install.json" {
			return nil
		}
		sum, err := fileDigest(path)
		if err != nil {
			return err
		}
		files[filepath.ToSlash(rel)] = sum
		return nil
	})
	return files, err
}

func (s installer) previous() (installation, error) {
	if _, err := os.Lstat(filepath.Join(s.root, "App")); os.IsNotExist(err) {
		return installation{}, nil
	}
	if within(filepath.Join(s.root, "App"), s.self) {
		return installation{}, fmt.Errorf("Для изменения установки запустите скачанный EXE вне папки App.")
	}
	old, err := readRecord(s.root)
	if err != nil {
		return old, fmt.Errorf("Папка App уже занята. %w", err)
	}
	if running(filepath.Join(s.root, playerPath)) {
		return old, errPlayerBusy
	}
	files, err := inventory(filepath.Join(s.root, "App"))
	if err != nil {
		return old, err
	}
	for key, sum := range files {
		if sum != old.Files[key] {
			return old, fmt.Errorf("Сохраните изменённый или добавленный файл вне папки App и повторите попытку. %s", key)
		}
	}
	return old, nil
}

func within(root, path string) bool {
	rel, err := filepath.Rel(filepath.Clean(root), filepath.Clean(path))
	return err == nil && filepath.IsLocal(rel)
}

func existing(root, rel string) ([]byte, error) {
	if err := plain(root, rel); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(root, rel))
	if os.IsNotExist(err) {
		return nil, nil
	}
	return data, err
}

func save(root, rel string, data []byte) error {
	path := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0600)
}

func copyLauncher(self, target string) error {
	f, err := os.Open(self)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	return writeNew(target, f, uint64(info.Size()))
}

func (s installer) prepare(stage string, o options, old installation) (installation, error) {
	i := installation{Product: product, Version: version, options: o, Enhanced: s.data.patched(), Models: len(o.Inputs) > 0 || o.KeepModels}
	if !i.Enhanced {
		i.Geometry = false
	}
	if i.Preset != "balanced" && i.Preset != "lite" && i.Preset != "high" {
		return i, fmt.Errorf("Выберите профиль графики.")
	}
	if o.KeepModels && (!old.Models || len(o.Inputs) != 0) {
		return i, fmt.Errorf("Выберите один вариант установки персонажей.")
	}
	settings, err := existing(s.root, configPath)
	if err != nil {
		return i, err
	}
	settings, err = i.settings(settings)
	if err != nil {
		return i, err
	}
	profile, err := existing(s.root, profilePath)
	if err != nil {
		return i, err
	}
	if profile != nil && (old.Product == "" || string(profile) != old.profile()) {
		return i, fmt.Errorf("Профиль spire-light.toml уже занят или изменён. Сохраните его отдельно.")
	}
	s.report(15, "Проверка и распаковка движка KJK")
	if err = s.data.extract("engine.zip", filepath.Join(stage, "App/Engine")); err != nil {
		return i, err
	}
	s.report(40, "Материалы «Эндар Спайр» и дымка Дантуина")
	variant := "full.zip"
	if o.Preset == "lite" {
		variant = "lite.zip"
	}
	for n, resource := range []string{variant, "haze.zip"} {
		if err = s.data.extract(resource, filepath.Join(stage, "App/Mods", i.layers()[n])); err != nil {
			return i, err
		}
	}
	// Keep the other set of ship materials offline for instant preset changes.
	other := "lite"
	if o.Preset == "lite" {
		other = "full"
	}
	if err = s.data.extract(other+".zip", filepath.Join(stage, "App/Variants/spire-light-"+other)); err != nil {
		return i, err
	}
	if i.Models {
		dst := filepath.Join(stage, modelDir)
		if o.KeepModels {
			s.report(52, "Перенос выбранных моделей")
			for k := range old.Files {
				if strings.HasPrefix(k, "Mods/spire-light-characters/") {
					if _, err = os.Stat(filepath.Join(s.root, "App", k)); err != nil {
						return i, fmt.Errorf("Не хватает файлов моделей. Выберите источники повторно.")
					}
				}
			}
			err = os.CopyFS(dst, os.DirFS(filepath.Join(s.root, modelDir)))
		} else {
			err = characters.Build(o.Inputs, dst, func(text string) { s.report(52, text) })
		}
		if err != nil {
			return i, err
		}
	}
	if err = save(stage, profilePath, []byte(i.profile())); err != nil {
		return i, err
	}
	if err = save(stage, configPath, settings); err != nil {
		return i, err
	}
	s.report(66, "Проверка профиля первой игры через KJK")
	if err = s.inspect(stage, i); err != nil {
		return i, err
	}
	// The engine check may initialise temporary settings; publish only ours.
	if err = save(stage, configPath, settings); err != nil {
		return i, err
	}
	if err = checkProfile(stage, i); err != nil {
		return i, err
	}
	s.report(81, "Проверка файлов установки")
	notice, err := resources.ReadFile("assets/GO-LICENSE.txt")
	if err != nil {
		return i, err
	}
	if err = save(stage, "App/GO-LICENSE.txt", notice); err != nil {
		return i, err
	}
	if err = copyLauncher(s.self, filepath.Join(stage, launcherPath)); err != nil {
		return i, err
	}
	if i.Files, err = inventory(filepath.Join(stage, "App")); err != nil {
		return i, err
	}
	i.PlayerSHA = i.Files["Engine/kjk.exe"]
	if len(i.PlayerSHA) != 64 {
		return i, fmt.Errorf("Не найден исполняемый файл движка.")
	}
	if o.Shortcut && ownedLink(old) != "" {
		i.ShortcutSHA = old.ShortcutSHA
	}
	return i, writeRecord(stage, i)
}

func writeRecord(root string, i installation) error {
	data, err := json.MarshalIndent(i, "", "  ")
	if err != nil {
		return err
	}
	// A failed shortcut metadata refresh must not truncate an existing record.
	path := filepath.Join(root, recordPath)
	tmp, err := os.CreateTemp(filepath.Dir(path), ".record-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return movePath(tmp.Name(), path)
}

type movedPath struct {
	from, to string
	info     os.FileInfo
}

// On Windows Lstat may defer resolving the file ID until SameFile, by
// which time the source path can refer to an entirely different file.
func moveIdentity(path string) (os.FileInfo, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if reparse(info) {
		return nil, fmt.Errorf("Обнаружена ссылка внутри установки. %s", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return f.Stat()
}

// A busy profile must not prevent recovery of the launcher. Reverse unrelated
// steps too, but never move a replacement written by another process or
// overwrite a path that has since been claimed.
func undoMoves(moves []movedPath) error {
	var failures []error
	for idx := len(moves) - 1; idx >= 0; idx-- {
		m := moves[idx]
		current, err := os.Lstat(m.to)
		if err == nil && (!os.SameFile(m.info, current) || reparse(current)) {
			err = fmt.Errorf("Файл изменился во время обновления. %s", m.to)
		}
		if err == nil {
			err = moveVacant(m.to, m.from)
		}
		if err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

// Move old paths only after validation. On error, reverse each completed
// move. Keep the backup if a concurrent file lock prevents rollback.
func replace(root, stage string, parts []string) error {
	return replaceParts(root, stage, parts, false)
}

func replaceParts(root, stage string, parts []string, upgrade bool) error {
	return replaceUsing(root, stage, parts, upgrade, moveVacant)
}

func replaceUsing(root, stage string, parts []string, upgrade bool, rename func(string, string) error) error {
	var backup string
	var err error
	if upgrade {
		backup, err = stageUpgradeJournal(root, stage, parts)
	} else {
		backup, err = os.MkdirTemp(root, ".previous-")
	}
	if err != nil {
		return err
	}
	var moves []movedPath
	move := func(from, to string) error {
		if err := os.MkdirAll(filepath.Dir(to), 0755); err != nil {
			return err
		}
		info, err := moveIdentity(from)
		if err != nil {
			return err
		}
		if err := rename(from, to); err != nil {
			return err
		}
		moves = append(moves, movedPath{from, to, info})
		return nil
	}
	for _, part := range parts {
		target := filepath.Join(root, part)
		if _, e := os.Lstat(target); e == nil {
			err = move(target, filepath.Join(backup, part))
		} else if !os.IsNotExist(e) {
			err = e
		}
		if err != nil {
			break
		}
		if stage != "" {
			if err = move(filepath.Join(stage, part), target); err != nil {
				break
			}
		}
	}
	if err != nil {
		if rollback := undoMoves(moves); rollback != nil {
			return fmt.Errorf("Откат выполнен частично. Резервная папка %s. %w", backup, errors.Join(err, rollback))
		}
		if upgrade {
			return errors.Join(err, retireUpgrade(root, backup, false))
		}
		os.RemoveAll(backup)
		return err
	}
	if upgrade {
		return retireUpgrade(root, backup, false)
	}
	if e := os.RemoveAll(backup); e != nil {
		return fmt.Errorf("Операция завершена. Закройте KJK и проверьте временную папку %s. %w", backup, e)
	}
	return nil
}

func ownedLink(i installation) string {
	if i.ShortcutSHA == "" {
		return ""
	}
	dir, err := desktop.Desktop()
	if err != nil {
		return ""
	}
	path := filepath.Join(dir, linkName+".lnk")
	info, err := os.Lstat(path)
	if err != nil || reparse(info) || !info.Mode().IsRegular() {
		return ""
	}
	if sum, err := fileDigest(path); err == nil && sum == i.ShortcutSHA {
		return path
	}
	return ""
}

func (s installer) install(o options) (string, error) {
	s.report(3, "Проверка обеих игр")
	if err := discover.Validate(o.K1, o.K2); err != nil {
		return "", err
	}
	target, err := destination(s.root)
	if err != nil {
		return "", err
	}
	for _, game := range []string{o.K1, o.K2} {
		path, err := filepath.EvalSymlinks(game)
		if err != nil {
			return "", err
		}
		if within(path, target) || within(target, path) {
			return "", fmt.Errorf("Папка установки пересекается с каталогом игры.")
		}
	}
	if err := os.MkdirAll(s.root, 0755); err != nil {
		return "", err
	}
	if err := realDir(s.root); err != nil {
		return "", err
	}
	state, err := s.snapshot()
	old := state.previous
	if err != nil {
		return "", err
	}
	stage, err := os.MkdirTemp(s.root, ".staging-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stage)
	i, err := s.prepare(stage, o, old)
	if err != nil {
		return "", err
	}
	s.report(94, "Подключение отдельного профиля")
	if err = s.confirm(state); err != nil {
		return "", err
	}
	parts := []string{"App", profilePath}
	// KJK needs the staged base profile and installation paths for validation.
	// An upgrade must leave the active session, game paths and key bindings
	// exactly as it found them, including keys unknown to this launcher.
	if !o.RetainSettings || state.settings == nil {
		parts = append(parts, configPath)
	}
	if state.launcher != nil {
		var p preferences
		if json.Unmarshal(state.launcher, &p) != nil || !validPreset(p.Preset) {
			return "", fmt.Errorf("Файл User/launcher.json занят или повреждён. Сохраните его отдельно.")
		}
		p.Preset = i.Preset
		p.Geometry = i.Geometry
		if !p.LocalModels && (!o.KeepModels || !i.Models) {
			p.Characters = i.Models
			if len(o.Inputs) > 0 && !supportsStockHeads(installedVariant(stage, i)) {
				p.Detail.pauseReplacements(i.Files, strings.TrimPrefix(modelDir, "App/")+"/", false, false)
			}
		}
		data, e := json.MarshalIndent(p, "", "  ")
		if e != nil {
			return "", e
		}
		if err = save(stage, prefsPath, data); err != nil {
			return "", err
		}
		parts = append(parts, prefsPath)
	}
	// A retained-profile upgrade publishes App last. Recovery can therefore
	// distinguish an interruption from a committed update without timestamps.
	journal := o.RetainSettings && old.Product == product
	if journal {
		parts = append(parts[1:], "App")
	}
	if err = replaceParts(s.root, stage, parts, journal); err != nil {
		return "", err
	}
	notice := ""
	if o.Shortcut && i.ShortcutSHA == "" && !o.RetainSettings {
		path, e := desktop.Link(filepath.Join(s.root, launcherPath), linkName)
		if e == nil {
			i.ShortcutSHA, e = fileDigest(path)
		}
		if e == nil {
			e = writeRecord(s.root, i)
		}
		if e != nil {
			notice = "Ярлык создать не удалось. " + e.Error()
		}
	} else if !o.Shortcut {
		if oldlink := ownedLink(old); oldlink != "" {
			if e := os.Remove(oldlink); e != nil {
				notice = e.Error()
			}
		}
	}
	s.report(100, "Spire Light установлен")
	return notice, nil
}

func (s installer) uninstall() error {
	s.report(10, "Проверка состава установки")
	state, err := s.snapshot()
	old := state.previous
	if err != nil {
		return err
	}
	if old.Product == "" {
		return fmt.Errorf("Установка не найдена.")
	}
	parts := []string{"App"}
	if checkProfile(s.root, old) == nil {
		parts = append(parts, profilePath)
	}
	s.report(70, "Удаление файлов Spire Light")
	if err = s.confirm(state); err != nil {
		return err
	}
	if err = replace(s.root, "", parts); err != nil {
		return err
	}
	if link := ownedLink(old); link != "" {
		if err = os.Remove(link); err != nil {
			return err
		}
	}
	s.report(100, "Удалено. Сохранения и настройки оставлены.")
	return nil
}

// Retain the active graphics customizations and the user's character pack.
// The existing installer stages and validates the whole bundle before commit.
func (s installer) upgrade(i installation) error {
	state, err := loadSession(s.root, i)
	if err != nil {
		return err
	}
	if err = retryPlayerBusy(context.Background(), state.ready); err != nil {
		return err
	}
	o := i.options
	o.Preset = state.p.Preset
	o.Geometry = state.p.Geometry
	o.KeepModels = i.Models
	o.RetainSettings = true
	o.Inputs = nil
	_, err = s.install(o)
	return err
}
