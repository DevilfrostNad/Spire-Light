package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"spirelight/characters"
	"spirelight/community"
	"spirelight/discover"
	"spirelight/feed"
	"spirelight/mods"
	"spirelight/steamcheck"
	"spirelight/translation"
)

const releases = "https://github.com/DevilfrostNad/Spire-Light/releases"
const kjkVersion = "0.26.1"
const archiveDir = "User/Downloads"

type catalogItem struct{ key, id, title, detail, author string }

var offerings = []catalogItem{
	{"jc", uniformID, "Форма Республики", "JCarter426  ·  CC BY-NC 4.0  ·  Модели и текстура формы", "https://github.com/JCarter426/KOTOR1-Republic-Soldier/releases"},
	{"panels", "sl-panels", "Эндар Спайр  /  Мягкая подсветка", "Spire Light  ·  Приглушённое свечение панелей в обоих отсеках", releases},
	{"hills", "sl-hills", "Дантуин  /  Дальние холмы", "Spire Light  ·  Более прозрачная дымка вокруг Анклава", releases},
}

type updateReport struct {
	app, engine feed.Release
	games       [2]steamcheck.Result
	ru          translation.Release
	ruErr       error
	packages    map[string]community.Release
	local       map[string]mods.Entry
	verified    bool
	scanned     bool
}

func localVersions(s session) updateReport {
	c, _ := mods.Catalog(s.root)
	return updateReport{local: c, games: [2]steamcheck.Result{steamcheck.Local(s.base.K1, steamcheck.K1), steamcheck.Local(s.base.K2, steamcheck.K2)}}
}

// Independent services fail independently. Neither game paths nor the locally
// installed mod list are included in these fixed metadata queries.
func checkAll(ctx context.Context, s session) updateReport {
	ctx, cancel := context.WithTimeout(ctx, 24*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	start := func(f func()) { wg.Add(1); go func() { defer wg.Done(); f() }() }
	var r updateReport
	var uniform community.Release
	start(func() { r.app, _ = feed.Check(ctx, version) })
	start(func() { r.engine, _ = feed.Upstream(ctx, kjkVersion) })
	start(func() { r.games[0] = steamcheck.Check(ctx, s.base.K1, steamcheck.K1) })
	start(func() { r.games[1] = steamcheck.Check(ctx, s.base.K2, steamcheck.K2) })
	start(func() { r.packages, _ = community.Supplements(ctx) })
	start(func() { uniform, _ = community.Check(ctx, "jc") })
	start(func() { r.ru, r.ruErr = translation.Check(ctx) })
	start(func() { r.local, _ = mods.Catalog(s.root) })
	start(func() {
		if s.p.ConfirmedTLK != "" {
			v, e := languageSignature(s)
			r.verified = e == nil && v == s.p.ConfirmedTLK
		}
	})
	wg.Wait()
	if r.packages == nil {
		r.packages = map[string]community.Release{}
	}
	if uniform.Version != "" {
		r.packages["jc"] = uniform
	}
	r.scanned = true
	return r
}
func (r updateReport) count(p preferences) int {
	n := 0
	if r.app.Newer {
		n++
	}
	for _, a := range offerings {
		if old, ok := r.local[a.id]; ok && feed.Newer(r.packages[a.key].Version, old.Version) {
			n++
		}
	}
	if nextArchive(p, r.ru) {
		n++
	}
	return n
}
func (r updateReport) summary(p preferences) string {
	if n := r.count(p); n > 0 {
		return fmt.Sprintf("Доступно обновлений — %d   /   Откройте «Обновления»", n)
	}
	if !r.scanned {
		return "Настройки сохраняются автоматически"
	}
	if r.app.Version == "" || len(r.packages) != len(offerings) || r.engine.Version == "" || r.ru.Version == "" {
		return "Часть источников недоступна   /   Обновления"
	}
	if r.games[0].Pending || r.games[1].Pending || r.games[0].Different || r.games[1].Different {
		return "Проверьте очередь загрузок Steam"
	}
	if r.engine.Newer {
		return "Есть новый KJK. Ждём совместимую сборку Spire Light."
	}
	return "Для Spire Light и пакетов каталога обновлений нет"
}
func (r updateReport) integrated() string {
	var rows []string
	for _, part := range [][3]string{{"full", "Full", "0.2.0"}, {"lite", "Lite", "0.2.0"}, {"haze", "Дымка", "0.4.0"}, {"characters", "Модели", "0.8.0"}} {
		v := part[2]
		if next := r.app.Components[part[0]]; feed.Newer(next, v) {
			v += " → " + next
		}
		rows = append(rows, part[1]+" "+v)
	}
	return strings.Join(rows, "    ·    ")
}
func installRemote(ctx context.Context, s session, pkg catalogItem, rel community.Release, update bool, prog func(int, string)) error {
	if rel.Key != pkg.key {
		return fmt.Errorf("Нет данных от автора. Повторите проверку.")
	}
	tmp, err := os.MkdirTemp(s.root, ".catalog-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	src, err := community.Download(ctx, rel, tmp, prog)
	if err != nil {
		return err
	}
	if pkg.key == "jc" {
		dst := filepath.Join(tmp, "uniform")
		if err = characters.Republic(src, dst, rel.Version); err != nil {
			return err
		}
		meta := fmt.Sprintf(`[mod]
id = "sl-jc-uniform"
name = "JC's Republic Soldier Fix"
version = "%s"
game = "k1"
tier = 1
engine_api = "0.4"
authors = ["JCarter426"]
license = "CC-BY-NC-4.0"
repository = "https://github.com/JCarter426/KOTOR1-Republic-Soldier"
description = "Local KJK packaging of the original uniform files. Credits in CREDITS.txt."
redistributable = false
[capabilities]
assets = true
`, rel.Version)
		if err = os.WriteFile(filepath.Join(dst, "mod.toml"), []byte(meta), 0600); err != nil {
			return err
		}
		src = dst
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if err = s.ready(); err != nil {
		return err
	}
	return mods.InstallCatalog(s.root, src, pkg.id, rel.Version, update)
}
func three(v string) string {
	if strings.Count(v, ".") == 1 {
		return v + ".0"
	}
	return v
}
func nextArchive(p preferences, r translation.Release) bool {
	if p.ArchiveSHA == "" || r.SHA256 == "" || r.SHA256 == p.ArchiveSHA {
		return false
	}
	return feed.Newer(three(r.Version), three(p.Archive))
}
func ruFile(root, hash string) string {
	if len(hash) != 64 || strings.Trim(hash, "0123456789abcdef") != "" {
		return ""
	}
	return filepath.Join(root, archiveDir, "KotOR-RU-"+hash+".zip")
}

// Keep prior archives intact. The launcher's only automated operation on
// translations is a download. It never runs code from the archive.
func receiveRU(ctx context.Context, s *session, r translation.Release, prog func(int, string)) error {
	dst := ruFile(s.root, r.SHA256)
	if dst == "" {
		return fmt.Errorf("Автор не предоставил сведения об архиве.")
	}
	if err := plain(s.root, archiveDir); err != nil {
		return err
	}
	dir := filepath.Dir(dst)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	if err := realDir(dir); err != nil {
		return err
	}
	if fi, e := os.Lstat(dst); os.IsNotExist(e) {
		tmp, err := os.MkdirTemp(dir, ".mvo-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(tmp)
		file, err := translation.Download(ctx, r, tmp, prog)
		if err != nil {
			return err
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		if err = publishArchive(file, dst); err != nil {
			return fmt.Errorf("Не удалось сохранить ZIP в User/Downloads. %w", err)
		}
	} else {
		if e != nil || reparse(fi) || !fi.Mode().IsRegular() || fi.Size() != r.Size {
			return fmt.Errorf("Путь к архиву занят. Проверьте User/Downloads.")
		}
		digest, err := fileDigest(dst)
		if err != nil || digest != r.SHA256 {
			return fmt.Errorf("Имеющийся ZIP изменён. Переместите его из User/Downloads.")
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	next := *s
	next.p.Archive = r.Version
	next.p.ArchiveSHA = r.SHA256
	if err := next.store(""); err != nil {
		return err
	}
	*s = next
	return nil
}
func languageSignature(s session) (string, error) {
	dir := s.p.RussianK1
	if dir == "" {
		return "", fmt.Errorf("Выберите папку с установленным переводом.")
	}
	data, err := discover.K1DataRoot(dir, s.base.K2)
	if err != nil {
		return "", err
	}
	file := filepath.Join(data, "dialog.tlk")
	if fi, e := os.Lstat(file); e == nil && fi.Mode().IsRegular() && !reparse(fi) {
		return fileDigest(file)
	}
	return "", fmt.Errorf("В папке перевода нет dialog.tlk.")
}

// A user's confirmation is recorded separately from the downloaded archive.
// A later change of TLK invalidates the association.
func confirmLanguage(s *session) error {
	path := ruFile(s.root, s.p.ArchiveSHA)
	if path == "" {
		return fmt.Errorf("Сначала скачайте перевод из лаунчера.")
	}
	if err := plain(s.root, archiveDir+"/"+filepath.Base(path)); err != nil {
		return err
	}
	if _, err := localization(s.p.RussianK1, s.base.K2); err != nil {
		return err
	}
	h, err := languageSignature(*s)
	if err != nil {
		return err
	}
	s.p.ConfirmedTLK = h
	s.p.Confirmed = s.p.ArchiveSHA
	return s.store("")
}

func availableArchive(root, sha string, length int64) bool {
	path := ruFile(root, sha)
	if path == "" || plain(root, archiveDir+"/"+filepath.Base(path)) != nil {
		return false
	}
	st, err := os.Lstat(path)
	return err == nil && st.Mode().IsRegular() && !reparse(st) && st.Size() == length
}

// The download and destination are on the same volume. Never replace a ZIP
// that appeared after we checked the destination.
func publishArchive(from, to string) error {
	if err := os.Link(from, to); err == nil {
		return nil
	}
	// Some volumes do not allow hard links. Reserve the destination, then
	// atomically replace only the empty placeholder we just created.
	f, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	before, err := f.Stat()
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	after, err := os.Lstat(to)
	if err != nil || !os.SameFile(before, after) || after.Size() != 0 {
		return fmt.Errorf("Папка загрузок изменилась.")
	}
	if err = movePath(from, to); err != nil {
		os.Remove(to)
	}
	return err
}
