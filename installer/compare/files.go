package compare

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Check every existing component, including Windows directory junctions.
// Don't follow a log path reported by KJK or a path supplied by a manifest.
func check(path string, directory bool) (os.FileInfo, error) {
	if !filepath.IsAbs(path) || path != filepath.Clean(path) || strings.HasPrefix(filepath.VolumeName(path), `\\`) {
		return nil, errors.New("Нужен абсолютный локальный путь без переходов между папками.")
	}
	if parent := filepath.Dir(path); parent != path {
		if _, err := check(parent, true); err != nil {
			return nil, err
		}
	}
	st, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if linked(st) || st.IsDir() != directory || (!directory && !st.Mode().IsRegular()) {
		return nil, fmt.Errorf("Обнаружена ссылка или неподходящий тип файла. %s", path)
	}
	return st, nil
}

func openFile(path string, limit int64) (*os.File, error) {
	st, err := check(path, false)
	if err != nil {
		return nil, err
	}
	if st.Size() > limit {
		return nil, fmt.Errorf("Слишком большой файл %s.", st.Name())
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	actual, err := f.Stat()
	if err != nil || !os.SameFile(st, actual) || actual.Size() != st.Size() {
		f.Close()
		return nil, errors.New("При чтении файл изменился.")
	}
	return f, nil
}

func read(path string, limit int64) ([]byte, error) {
	f, err := openFile(path, limit)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if int64(len(data)) > limit {
		return nil, errors.New("Превышен допустимый размер файла.")
	}
	return data, err
}

func write(path string, data []byte) error {
	if _, err := check(filepath.Dir(path), true); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return errors.Join(err, f.Close())
}

func (cfg Config) validate() (string, error) {
	return cfg.sceneFolder(module, "Comparisons")
}

func (cfg Config) sceneFolder(scene, output string) (string, error) {
	for _, path := range []string{cfg.Root, cfg.K1, cfg.K2} {
		if _, err := check(path, true); err != nil {
			return "", err
		}
	}
	if _, err := check(cfg.Exe, false); err != nil {
		return "", err
	}
	for _, name := range []string{"chitin.key", "dialog.tlk", "modules/" + scene + ".rim"} {
		if _, err := check(filepath.Join(cfg.K1, name), false); err != nil {
			return "", fmt.Errorf("Проверьте файлы KOTOR I. %w", err)
		}
	}
	if _, err := os.Lstat(filepath.Join(cfg.K1, "modules", scene+".mod")); !os.IsNotExist(err) {
		return "", fmt.Errorf("Для съёмки нужна копия KOTOR I без замены модуля %s.mod.", scene)
	}
	out := filepath.Join(cfg.Root, "User", output)
	for _, base := range []string{cfg.K1, cfg.K2, cfg.Pack} {
		if base == "" {
			continue
		}
		if _, err := check(base, true); err != nil {
			return "", err
		}
		if rel, err := filepath.Rel(base, out); err == nil && filepath.IsLocal(rel) {
			return "", errors.New("Кадры нельзя сохранять в папках игры или моделей.")
		}
	}
	if _, err := check(filepath.Dir(out), true); err != nil {
		return "", err
	}
	if err := os.Mkdir(out, 0700); err != nil && !os.IsExist(err) {
		return "", err
	}
	_, err := check(out, true)
	return out, err
}

// K1 appearance 378 uses the male N_RepSold body and N_TraskH head.
// Avoid copying the rest of the crew or interpreting a mod's code, rules
// or profile. A female uniform, another soldier's head, a material alone or
// a variant for another outfit can't justify a Trask comparison.
var portraitFile = regexp.MustCompile(`^(?:n_traskh_slp\.tga|(?:n_traskh|n_repsold)(?:\.md[lx]|(?:01)?(?:_?(?:b|n|bump)|_rm|_h|_e)?\.(?:tga|tpc|txi)))$`)

// IsPortraitAsset reports whether a basename belongs to the Trask portrait.
func IsPortraitAsset(name string) bool { return portraitFile.MatchString(strings.ToLower(name)) }

type asset struct {
	Name, Source, SHA256 string
	Size                 int64
}

func (cfg Config) preparePack(ctx context.Context, work string) (bool, error) {
	if player, ok := cfg.Subject.playerHead(); ok {
		return player.prepare(ctx, work)
	}
	pack, uniform := cfg.Pack, cfg.Uniform
	if pack == "" {
		return false, nil
	}
	raw, err := read(filepath.Join(pack, "spire-manifest.json"), 16<<20)
	if err != nil {
		return false, err
	}
	var m struct {
		Schema int
		Game   string
		Files  []asset
	}
	if json.Unmarshal(raw, &m) != nil || m.Schema != 1 || m.Game != "k1" || len(m.Files) == 0 {
		return false, errors.New("Неверный манифест комплекта персонажей Spire Light.")
	}
	files := map[string]asset{}
	var carth carthInventory
	for _, f := range m.Files {
		name := strings.ToLower(f.Name)
		if cfg.Subject == Carth {
			if !carth.add(name) {
				continue
			}
		} else if uniform == NoUniform {
			if !IsPortraitAsset(name) {
				continue
			}
		} else {
			if strings.HasPrefix(name, "n_traskh") {
				return false, errors.New("В комплекте формы обнаружена замена головы.")
			}
			if !uniform.accepts(name) {
				continue
			}
			if f.Source != "jc" {
				return false, errors.New("Неизвестный источник формы.")
			}
		}
		if _, ok := files[name]; ok || f.Source == "" || f.Size <= 0 || f.Size > 256<<20 || len(f.SHA256) != 64 {
			return false, fmt.Errorf("Неверная запись в манифесте. %s", f.Name)
		}
		files[name] = f
	}
	if cfg.Subject == Carth {
		if err := carth.validate(files); err != nil {
			return false, err
		}
	} else if uniform != NoUniform {
		body := uniform.body()
		if files[body+".mdl"].Name == "" || files[body+".mdx"].Name == "" {
			return false, errors.New("В комплекте нет выбранной модели формы Республики.")
		}
		if uniform == FemaleUniform && files["n_repsold_f01.tpc"].Name == "" && files["n_repsold_f01.tga"].Name == "" {
			return false, errors.New("Нет текстуры женской формы Республики.")
		}
	}
	if len(files) == 0 {
		return false, nil
	}
	for name, f := range files {
		ext := filepath.Ext(name)
		stem := strings.TrimSuffix(name, ext)
		switch ext {
		case ".mdl", ".mdx":
			if files[stem+".mdl"].Source != f.Source || files[stem+".mdx"].Source != f.Source {
				return false, fmt.Errorf("Для %s нужна пара MDL и MDX из одного комплекта.", stem)
			}
		case ".tga", ".tpc", ".txi":
			if base, ok := strings.CutSuffix(stem, "_slp"); ok && (files[base+"_rm.tpc"].Name != "" || files[base+"_rm.tga"].Name != "") {
				return false, fmt.Errorf("Для %s выберите одну карту — _slp.tga или _rm.", base)
			}
			for _, suffix := range []string{"_n", "_rm", "_h", "_e", "_slp"} {
				if base, ok := strings.CutSuffix(stem, suffix); ok && files[base+".tga"].Source != f.Source && files[base+".tpc"].Source != f.Source {
					return false, fmt.Errorf("Для карты %s нужна базовая текстура того же комплекта.", name)
				}
			}
			if (files[stem+".tga"].Name == "") == (files[stem+".tpc"].Name == "") {
				return false, fmt.Errorf("Для %s нужна одна текстура TGA или TPC.", stem)
			}
		}
	}
	dir := filepath.Join(work, "assets", "Override")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return false, err
	}
	for name, f := range files {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		if err := copyAsset(filepath.Join(pack, "Override", f.Name), filepath.Join(dir, name), f); err != nil {
			return false, err
		}
	}
	return true, nil
}

func copyAsset(src, dst string, meta asset) error {
	f, err := openFile(src, meta.Size)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := check(filepath.Dir(dst), true); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	sum := sha256.New()
	n, err := io.Copy(io.MultiWriter(out, sum), io.LimitReader(f, meta.Size+1))
	if err = errors.Join(err, out.Close()); err != nil {
		return err
	}
	if n != meta.Size || hex.EncodeToString(sum.Sum(nil)) != meta.SHA256 {
		return fmt.Errorf("Проверка %s не пройдена. Соберите комплект персонажей заново.", meta.Name)
	}
	return nil
}
