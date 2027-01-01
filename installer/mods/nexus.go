package mods

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"sort"
	"strings"

	"spirelight/characters"
)

// Only author pages, never CDN links, credentials or third-party assets.
// Numbers are specific to Nexus' KOTOR I domain.
type NexusMod struct {
	Number             int
	Name, Author, Hint string
	prefix             string
}

var nexusPicks = [...]NexusMod{
	{41, "High Quality Stars and Nebulas", "Kexikus", "Звёзды и туманности", "lsp_"},
	{69, "High Quality Skyboxes II", "Kexikus", "Небо и горизонты", ""},
	{1360, "Ultimate Taris High Resolution", "ShiningRedHD", "Тарис", "lts_"},
	{1368, "Ultimate Dantooine High Resolution", "ShiningRedHD", "Дантуин", "lda_"},
	{1364, "Ultimate Tatooine High Resolution", "ShiningRedHD", "Татуин", "lta_"},
	{1366, "Ultimate Manaan High Resolution", "ShiningRedHD", "Манаан", "lma_"},
	{1367, "Ultimate Korriban High Resolution", "ShiningRedHD", "Коррибан", "lko_"},
}

func NexusCatalog() []NexusMod { return append([]NexusMod(nil), nexusPicks[:]...) }
func (m NexusMod) ID() string  { return fmt.Sprintf("nexus-k1-%d", m.Number) }
func (m NexusMod) URL() string {
	return fmt.Sprintf("https://www.nexusmods.com/kotor/mods/%d", m.Number)
}
func (e Entry) IsNexus() bool {
	for _, m := range nexusPicks {
		if m.ID() == e.ID {
			return true
		}
	}
	return false
}

type nexusImport struct {
	NexusMod
	ctx    context.Context
	report func(int, string)
	last   int
}

// ImportNexus accepts a local selection only. Finish all validation in the
// existing staging area and commit to the same index as other local layers.
func ImportNexus(ctx context.Context, root, source string, number int, progress func(int, string)) (Entry, error) {
	if err := ctx.Err(); err != nil {
		return Entry{}, err
	}
	for _, m := range nexusPicks {
		if m.Number == number {
			return importPack(root, source, &nexusImport{m, ctx, progress, -1})
		}
	}
	return Entry{}, errors.New("Выберите мод из списка Nexus для KOTOR I.")
}

func (nx *nexusImport) tick(i, total int) error {
	if percent := 100 * i / total; nx.report != nil && percent != nx.last {
		nx.last = percent
		nx.report(percent, fmt.Sprintf("Импортируем файлы  ·  %d из %d", i+1, total))
	}
	return nx.ctx.Err()
}

func (m NexusMod) manifest() part {
	// No trustworthy upstream version is available from a legacy Override.
	// Use a local placeholder and never enroll it in catalog updates.
	return legacyManifest(m.ID(), m.Name, "0.0.0", m.Author, m.URL())
}

func legacyManifest(id, name, version, author, url string) part {
	body := fmt.Sprintf(`[mod]
id = %q
name = %q
version = %q
authors = [%q]
repository = %q
redistributable = false
game = "k1"
tier = 1
engine_api = "0.4"

[capabilities]
assets = true
`, id, name, version, author, url)
	return part{name: "mod.toml", size: int64(len(body)), open: func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader(body)), nil }}
}

var skyTexture = regexp.MustCompile(`^(lts|lda|lta|lma|lko)_b?sky`)

// Check for distinctive resources, not just a user-editable archive name.
// These are family hints, not proof of authenticity or completeness.
func (nx *nexusImport) convert(input []part) ([]part, error) {
	files := make(map[string]part)
	skies := map[string]bool{}
	match, model := false, false
	var total int64
	for _, p := range input {
		if err := nx.ctx.Err(); err != nil {
			return nil, err
		}
		name := strings.ToLower(path.Base(p.name))
		ext := path.Ext(name)
		stem := strings.TrimSuffix(name, ext)
		if documentation(name) || ext == ".pdf" || ext == ".rtf" || ext == ".url" || ext == ".webp" {
			continue
		}
		if _, ok := files[name]; ok {
			return nil, fmt.Errorf("Файл %s встречается дважды. Выберите папку одного варианта.", name)
		}
		if stem == "" || strings.HasPrefix(stem, "lhr_") {
			return nil, fmt.Errorf("Ресурс %s не подходит для этого набора. Файлы Эндар Спайр оставьте отдельно.", name)
		}
		switch ext {
		case ".tpc", ".tga":
			sky := skyTexture.MatchString(stem)
			if sky {
				skies[stem[:3]] = true
			}
			if nx.Number == 41 {
				match = match || strings.HasPrefix(stem, "lsp_stars") || strings.HasPrefix(stem, "lsp_nebula")
			} else if nx.Number != 69 && !sky && strings.HasPrefix(stem, nx.prefix) {
				match = true
			}
		case ".txi":
		case ".mdl", ".mdx", ".wok", ".lyt", ".vis":
			if nx.Number != 69 {
				return nil, fmt.Errorf("В пакете текстур есть %s. Выберите только текстуры KOTOR I.", name)
			}
			model = model || ext == ".mdl"
		default:
			return nil, fmt.Errorf("Файл %s не поддерживается. Выберите основной набор данных без установщиков и патчей.", name)
		}
		files[name] = p
		total += p.size
	}
	if nx.Number == 69 {
		match = model && len(skies) >= 2
	}
	if !match {
		return nil, fmt.Errorf("Не найдены характерные файлы %s. Выберите один полный основной пакет для KOTOR I.", nx.Name)
	}
	meta := nx.manifest()
	if len(files)+2 > maxFiles || total+meta.size > maxTotal {
		return nil, errors.New("Слишком большой набор. Попробуйте вариант TPC.")
	}
	parts := []part{meta}
	for name, p := range files {
		stem := strings.TrimSuffix(name, path.Ext(name))
		_, tpc := files[stem+".tpc"]
		_, tga := files[stem+".tga"]
		if tpc && tga {
			return nil, fmt.Errorf("Два варианта %s. Выберите только TPC или только TGA.", stem)
		}
		mdxSize := int64(-1)
		switch path.Ext(name) {
		case ".txi":
			if !tpc && !tga {
				return nil, fmt.Errorf("Для %s нет текстуры TGA или TPC.", name)
			}
		case ".mdl":
			if companion, ok := files[stem+".mdx"]; ok {
				mdxSize = companion.size
			}
		case ".mdx":
			if _, ok := files[stem+".mdl"]; !ok {
				return nil, fmt.Errorf("У %s нет парного MDL.", name)
			}
		}
		parts = append(parts, part{name: "Override/" + name, size: p.size, open: func() (io.ReadCloser, error) {
			return checkedResource(nx.ctx, p, name, mdxSize)
		}})
	}
	// The later integrity pass reads the staged tree through the normal KJK scanner.
	sort.Slice(parts, func(i, j int) bool { return parts[i].name < parts[j].name })
	return parts, nil
}

type resourceReader struct {
	ctx context.Context
	io.Reader
	io.Closer
}

func (r resourceReader) Read(b []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.Reader.Read(b)
}

// Verify the same stream we copy. Large texture packs never reside in memory.
func checkedResource(ctx context.Context, p part, name string, mdxSize int64) (io.ReadCloser, error) {
	f, err := p.open()
	if err != nil {
		return nil, err
	}
	head := make([]byte, min(p.size, 128))
	if _, err = io.ReadFull(f, head); err == nil {
		err = characters.ValidateHeader(name, head, p.size, mdxSize)
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return resourceReader{ctx, characters.ResourceStream(name, head, f), f}, nil
}
