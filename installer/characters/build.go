package characters

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Preserve the character pack's own 0.8 format, including compatibility with
// source/characters/integrate.py --verify and testing/characters.
const modTOML = `[mod]
id = "spire-light-characters"
name = "Spire Light - Characters"
version = "0.8.0"
game = "k1"
tier = 1
engine_api = "0.4"
description = "Локальный комплект персонажей KOTOR I. Источники и состав перечислены в spire-manifest.json."
redistributable = false

[capabilities]
assets = true
`

type asset struct {
	Name      string `json:"name"`
	Source    string `json:"source"`
	Family    string `json:"family"`
	Size      int64  `json:"size"`
	SHA256    string `json:"sha256"`
	Generated bool   `json:"generated,omitempty"`
}

type manifest struct {
	Schema    int                          `json:"schema"`
	Version   string                       `json:"version"`
	Game      string                       `json:"game"`
	Sources   map[string]map[string]string `json:"sources"`
	Decisions []decision                   `json:"decisions"`
	Files     []asset                      `json:"files"`
}

func (m manifest) metadata(folder string, catalog map[string]Source) error {
	var text strings.Builder
	text.WriteString("Spire Light 0.8.0 · KOTOR I · Local build\n")
	text.WriteString("Local use only. Keep the original readmes. Do not upload this assembled folder.\n")
	text.WriteString("Sources selected by the user. Versions below identify the target editions, not a file signature.\n")
	for _, key := range slices.Sorted(maps.Keys(m.Sources)) {
		s := catalog[key]
		m.Sources[key] = map[string]string{"label": s.Label, "author": s.Author, "name": s.Name, "version": s.Version, "url": s.URL}
		fmt.Fprintf(&text, "\n%s · %s · %s\n%s\n", s.Name, s.Version, s.Author, s.URL)
		if key == "jc" {
			text.WriteString("CC BY-NC 4.0  https://creativecommons.org/licenses/by-nc/4.0/\n")
		}
		text.WriteString("Selected resources copied unchanged. Original assets belong to their respective owners.\n")
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	for name, body := range map[string][]byte{
		"mod.toml":            []byte(modTOML),
		"CREDITS.txt":         []byte(text.String()),
		"spire-manifest.json": append(data, '\n'),
	} {
		if err := os.WriteFile(filepath.Join(folder, name), body, 0600); err != nil {
			return err
		}
	}
	return nil
}

func (files entries) copyOne(folder, name string, buf []byte) (string, error) {
	e := files[name]
	src, err := e.open()
	if err != nil {
		return "", err
	}
	defer src.Close()
	head := buf[:min(e.size, 128)]
	if _, err := io.ReadFull(src, head); err != nil {
		return "", err
	}
	if err := checkHeader(name, head, files); err != nil {
		return "", err
	}
	e.shape = shapeOf(name, head)
	target, err := os.OpenFile(filepath.Join(folder, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "", err
	}
	hash := sha256.New()
	// The first read replays head from the start of buf. Read one byte
	// beyond the declared length to force ZIP CRC and TGA validation.
	stream := ResourceStream(name, head, src)
	total, err := io.CopyBuffer(io.MultiWriter(target, hash), io.LimitReader(stream, e.size+1), buf)
	if err == nil && total != e.size {
		err = errors.New("Размер исходного файла изменился.")
	}
	closeErr := target.Close()
	if err != nil {
		return "", err
	}
	if closeErr != nil {
		return "", closeErr
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func unused(file string) error {
	_, err := os.Lstat(file)
	if err == nil {
		return errors.New("Папка результата уже существует. Выберите новую папку.")
	}
	if !os.IsNotExist(err) {
		return err
	}
	return nil
}

// Build stages a validated local mod in a private sibling directory. The
// destination appears only after every selected file has been copied.
// Its parent must already exist and the destination itself must be new.
func Build(inputs map[string]string, out string, progress func(string)) error {
	return BuildWithOptions(inputs, out, Options{}, progress)
}

// Options controls locally generated additions to a character pack.
type Options struct {
	FacialAnimation bool // Legacy option enabling both speech and eyelids.
	Speech          bool
	Eyelids         bool
}

// BuildWithOptions accepts the same inputs as Build. Facial settings are
// generated only for supported head models selected from those inputs.
func BuildWithOptions(inputs map[string]string, out string, opts Options, progress func(string)) error {
	return assemble(inputs, out, progress, "", opts)
}

// Republic imports only the supported uniform from the author’s release.
func Republic(zip, out, version string) error {
	return assemble(map[string]string{"jc": zip}, out, nil, version, Options{})
}

func assemble(inputs map[string]string, out string, progress func(string), jcVersion string, opts Options) error {
	if progress == nil {
		progress = func(string) {}
	}
	if len(inputs) == 0 {
		return errors.New("Выберите хотя бы один источник моделей.")
	}
	catalog := map[string]Source{}
	for _, src := range Sources {
		if src.Key == "jc" && jcVersion != "" {
			src.Version = jcVersion
		}
		catalog[src.Key] = src
	}
	for key := range inputs {
		if _, ok := catalog[key]; !ok {
			return errors.New("Неизвестный источник моделей.")
		}
	}
	dst, err := filepath.Abs(out)
	if err != nil {
		return err
	}
	if err := unused(dst); err != nil {
		return err
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(dst))
	if err != nil {
		return err
	}
	dst = filepath.Join(parent, filepath.Base(dst))
	available := inventory{}
	var archives []*os.File
	defer func() {
		for _, f := range archives {
			f.Close()
		}
	}()
	for _, src := range Sources {
		file, ok := inputs[src.Key]
		if !ok {
			continue
		}
		progress(src.Label + " · проверка")
		if err := available.scan(src, file, dst, &archives); err != nil {
			return fmt.Errorf("%s — %w", src.Label, err)
		}
	}
	selected, decisions, err := available.choose(catalog, progress)
	if err != nil {
		return err
	}
	settings := opts.facialSettings()
	var profiles []asset
	if settings != "" {
		profiles = selected.facialProfiles(settings)
		progress(fmt.Sprintf("Профилей мимики для выбранных моделей — %d.", len(profiles)))
	}
	total := int64(len(profiles) * len(settings))
	models := 0
	for name, e := range selected {
		total += e.size
		if strings.HasSuffix(name, ".mdl") {
			models++
		}
	}
	if total == 0 || total > maxTotal {
		return errors.New("Размер комплекта должен быть больше нуля и не превышать 6 ГиБ.")
	}
	progress(fmt.Sprintf("Моделей — %d, файлов — %d, объём — %.1f МиБ.", models, len(selected)+len(profiles), float64(total)/(1<<20)))
	tmp, err := os.MkdirTemp(parent, ".spire-characters-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	pack := filepath.Join(tmp, "pack")
	folder := filepath.Join(pack, "Override")
	if err := os.MkdirAll(folder, 0700); err != nil {
		return err
	}
	m := manifest{Schema: 1, Version: "0.8.0", Game: "k1", Decisions: decisions, Sources: map[string]map[string]string{}}
	buf := make([]byte, 1<<20)
	var copied, reported int64
	for _, name := range slices.Sorted(maps.Keys(selected)) {
		e := selected[name]
		sum, err := selected.copyOne(folder, name, buf)
		if err != nil {
			return fmt.Errorf("%s — %w", name, err)
		}
		copied += e.size
		if copied-reported >= 128<<20 {
			progress(fmt.Sprintf("Персонажи · скопировано %d из %d МиБ.", copied>>20, total>>20))
			reported = copied
		}
		m.Sources[e.source] = nil
		m.Files = append(m.Files, asset{Name: name, Source: e.source, Family: e.family, Size: e.size, SHA256: sum})
	}
	if err := selected.validateMaps(); err != nil {
		return err
	}
	if len(profiles) != 0 {
		if err := os.Mkdir(filepath.Join(pack, "models"), 0700); err != nil {
			return err
		}
		for _, profile := range profiles {
			if err := os.WriteFile(filepath.Join(pack, profile.Name), []byte(settings), 0600); err != nil {
				return err
			}
		}
		m.Files = append(m.Files, profiles...)
	}
	if err := m.metadata(pack, catalog); err != nil {
		return err
	}
	if err := unused(dst); err != nil {
		return err
	}
	return os.Rename(pack, dst)
}
