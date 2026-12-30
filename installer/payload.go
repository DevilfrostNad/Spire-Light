package main

import (
	"archive/zip"
	"crypto/sha256"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

//go:embed assets
var resources embed.FS

const (
	version       = "1.5.0-preview.1"
	engineVersion = "1.2.0"
	edgeVersion   = "1.3.0-dev.1"
	detailPatch   = "bb337c39b9e028d2a4ccbc9751289d6fc88fb0a8c47fcc372e235029bf1dcfeb"
	portraitPatch = "59fc4353d5faa74137c5421063472c431af7e6beced098198beb84d173f42217"
	upstream      = "5a13aa7ed31306242c46bd0d2c51ba545148d944"
	patch         = "8c93e1a88d87ac7e63b5dba6a4c8b67fba409bc9e0c7c9eebcf22a1df4fbc959"
	standardSHA   = "f1b2fedb1bc3c916c766a7bbaa4231d81cb006fdcf1738dff6376988aae7fc40"
)

var packs = map[string]string{
	"full.zip": "125c74ee248af226eac5edd23f2f91d8ba0432250d0215559d680cfac9dad234",
	"lite.zip": "a878b9841ed778dc459df12423da8ae8e472a17478725533a57c6cdc57d250c8",
	"haze.zip": "18d2d62d505be8d95a3ef98aa15856d6294b7aa003938169f3daa8373cad72aa",
}

func digest(src io.Reader) (string, error) {
	h := sha256.New()
	_, err := io.Copy(h, src)
	return fmt.Sprintf("%x", h.Sum(nil)), err
}

func fileDigest(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	return digest(f)
}

type payload struct {
	fs   fs.FS
	sums map[string]string
}

func bundled() (payload, error) {
	root, err := fs.Sub(resources, "assets")
	if err != nil {
		return payload{}, err
	}
	hashData, err := fs.ReadFile(root, "hashes.json")
	var sums map[string]string
	if err != nil || json.Unmarshal(hashData, &sums) != nil || len(sums) != 4 || len(sums["engine.zip"]) != 64 {
		return payload{}, fmt.Errorf("В этом файле нет готовой сборки. Скачайте установщик со страницы Releases.")
	}
	for name, h := range packs {
		if sums[name] != h {
			return payload{}, fmt.Errorf("Неизвестная версия пакета %s.", name)
		}
	}
	return payload{root, sums}, nil
}

func (p payload) patched() bool { return p.sums["engine.zip"] != standardSHA }

func (p payload) extract(name, dir string) error {
	f, err := p.fs.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	h, err := digest(f)
	if err != nil || h != p.sums[name] {
		return fmt.Errorf("Не совпала контрольная сумма %s. Скачайте установщик заново.", name)
	}
	stat, err := f.Stat()
	if err != nil {
		return err
	}
	ra, ok := f.(io.ReaderAt)
	if !ok {
		return fmt.Errorf("Не удалось открыть встроенный архив %s.", name)
	}
	archive, err := zip.NewReader(ra, stat.Size())
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	return extract(archive, dir, name == "engine.zip", p.patched())
}

func extract(archive *zip.Reader, dir string, engine, patched bool) error {
	required := map[string]bool{"mod.toml": true}
	if engine {
		required = map[string]bool{"kjk.exe": true, "LICENSE.txt": true, "NOTICE.txt": true, "THIRD-PARTY-LICENSES.html": true}
		if patched {
			required["SPIRE-ENGINE.json"] = true
		}
	}
	var total uint64
	for _, entry := range archive.File {
		name := entry.Name
		if entry.FileInfo().IsDir() {
			continue
		}
		if engine && !patched {
			var ok bool
			name, ok = strings.CutPrefix(name, "kjk-v0.26.1-windows-x86_64/")
			if !ok || !required[name] {
				continue
			}
		}
		if !fs.ValidPath(name) || !filepath.IsLocal(name) || strings.ContainsAny(name, "\\:") || !entry.Mode().IsRegular() || (engine && !required[name]) {
			return fmt.Errorf("Неожиданный файл в пакете. %s", name)
		}
		if entry.UncompressedSize64 > 500<<20 || total+entry.UncompressedSize64 > 1<<30 {
			return fmt.Errorf("Слишком большой файл %s", name)
		}
		total += entry.UncompressedSize64
		target := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}
		r, err := entry.Open()
		if err != nil {
			return err
		}
		err = writeNew(target, r, entry.UncompressedSize64)
		r.Close()
		if err != nil {
			return err
		}
		delete(required, name)
	}
	if len(required) != 0 {
		return fmt.Errorf("Архив содержит не все файлы. %v", required)
	}
	if engine && patched {
		var m struct {
			Engine, Spire, Commit, SHA256 string
			Patch                         string  `json:"patch_sha256"`
			Detail                        string  `json:"detail_sha256"`
			Portraits                     string  `json:"portraits_sha256"`
			Edges                         *string `json:"edges_sha256"`
		}
		data, err := os.ReadFile(filepath.Join(dir, "SPIRE-ENGINE.json"))
		if err != nil {
			return err
		}
		sha, err := fileDigest(filepath.Join(dir, "kjk.exe"))
		valid := err == nil && json.Unmarshal(data, &m) == nil &&
			m.Engine == "0.26.1" && m.Commit == upstream && m.Patch == patch &&
			m.Portraits == portraitPatch && m.Detail == detailPatch && sha == m.SHA256
		preview := m.Spire == engineVersion && m.Edges == nil
		dev := m.Spire == edgeVersion && m.Edges != nil && *m.Edges == edgePatch
		if !valid || (!preview && !dev) {
			return fmt.Errorf("Движок не прошёл проверку версии и контрольной суммы.")
		}
	}
	return nil
}

func writeNew(target string, r io.Reader, size uint64) error {
	f, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0755)
	if err != nil {
		return err
	}
	n, err := io.Copy(f, io.LimitReader(r, int64(size)+1))
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if n != int64(size) {
		return fmt.Errorf("Файл повреждён. %s", target)
	}
	return closeErr
}
