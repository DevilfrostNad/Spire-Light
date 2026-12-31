package main

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"spirelight/discover"
)

const russianProject = "https://rgmvo.ru/game/star-wars-knights-of-the-old-republic/"

// Mirrors fmt_odyssey::text::CodePage::of. Never rely on the numeric
// language flag (a Windows-1251 release can identify itself as English).
type languageInfo struct {
	Cyrillic, UTF8, Voice, Movies, Overrides bool
	Samples                                  int
	Fonts                                    bool
	SampleLimited                            bool
}

func inspectTLK(path string) (languageInfo, error) {
	var info languageInfo
	f, err := os.Open(path)
	if err != nil {
		return info, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return info, err
	}
	var header [20]byte
	fail := fmt.Errorf("Неверная таблица dialog.tlk. Нужен формат TLK V3.0.")
	if _, err := io.ReadFull(f, header[:]); err != nil || string(header[:8]) != "TLK V3.0" {
		return info, fail
	}
	u := binary.LittleEndian.Uint32
	count, base := int64(u(header[12:])), int64(u(header[16:]))
	if count < 1 || count > 2_000_000 || base < 20+40*count || base > st.Size() {
		return info, fail
	}
	var row [40]byte
	var ascii, high, utf int
	// Keep the previous total read bound, but never cut a line midway.
	// KJK counts every byte of the first 4000 nonempty strings.
	const sampleLines = 4000
	remaining := int64(sampleLines * 4096)
	buf := make([]byte, 4096)
	// Validate the full index even after the language sample is complete.
	// Keep sequential row reads independent of the sampled strings.
	rows := bufio.NewReaderSize(io.NewSectionReader(f, 20, 40*count), 40*1024)
	for j := int64(0); j < count; j++ {
		if _, err = io.ReadFull(rows, row[:]); err != nil {
			return info, fail
		}
		off, size := base+int64(u(row[28:])), int64(u(row[32:]))
		if u(row[:])&1 == 0 {
			continue
		}
		if off > st.Size() || size > st.Size()-off {
			return info, fmt.Errorf("Запись %d выходит за границы dialog.tlk. Проверьте целостность выбранной копии игры.", j)
		}
		if size == 0 || info.Samples >= sampleLines || info.SampleLimited {
			continue
		}
		if size > remaining {
			info.SampleLimited = true
			continue
		}
		remaining -= size
		if size > int64(len(buf)) {
			buf = make([]byte, size)
		}
		b := buf[:size]
		if _, err := f.ReadAt(b, off); err != nil {
			return info, fail
		}
		for _, c := range b {
			if c >= 0xc0 {
				high++
			} else if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' {
				ascii++
			}
		}
		if utf8.Valid(b) {
			for _, c := range string(b) {
				if c >= 'А' && c <= 'я' || c == 'Ё' || c == 'ё' {
					utf++
				}
			}
		}
		info.Samples++
	}
	if info.SampleLimited {
		return info, nil
	}
	if info.Samples == 0 {
		return info, fail
	}
	info.UTF8 = high > 0 && utf*2 > high
	info.Cyrillic = high > ascii && !info.UTF8
	return info, nil
}
func localization(path, k2 string) (languageInfo, error) {
	dir, err := discover.K1DataRoot(path, k2)
	if err != nil {
		return languageInfo{}, err
	}
	info, err := inspectTLK(filepath.Join(dir, "dialog.tlk"))
	if err != nil {
		return info, err
	}
	// A directory or voice filename does not prove which actors are heard.
	info.Voice = hasMedia(filepath.Join(dir, "streamwaves"), 2, ".wav", ".mp3")
	info.Movies = hasMedia(filepath.Join(dir, "Movies"), 0, ".bik")
	info.Overrides = hasMedia(filepath.Join(dir, "Override"), 0, ".tga", ".tpc", ".txi", ".dlg", ".wav")
	if info.Cyrillic && info.Overrides {
		info.Fonts = hasDialogueFont(filepath.Join(dir, "Override"))
	}
	return info, nil
}

// Only report loose font resources. Their names do not prove which alphabet
// is drawn, and a translation can also supply fonts inside its game archives.
func hasDialogueFont(dir string) bool {
	st, err := os.Lstat(dir)
	if err != nil || !st.IsDir() || reparse(st) {
		return false
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, entry := range files {
		name := strings.ToLower(entry.Name())
		ext := filepath.Ext(name)
		if ext != ".tga" && ext != ".tpc" {
			continue
		}
		switch strings.TrimSuffix(name, ext) {
		case "dialogfont10x10", "dialogfont10x10a", "dialogfont10x10b",
			"dialogfont12x16", "dialogfont16x16", "dialogfont16x16a", "dialogfont16x16b",
			"dialogfont32x32", "fnt_d10x10b", "fnt_d16x16", "fnt_d16x16a", "fnt_d16x16b", "fnt_dialog16x16":
			if info, err := entry.Info(); err == nil && info.Mode().IsRegular() && !reparse(info) && info.Size() > 0 {
				return true
			}
		}
	}
	return false
}

const languageFolderHelp = "Для перевода выбери отдельную копию KOTOR I с таблицей dialog.tlk."

func (i languageInfo) fontHint() string {
	if !i.Cyrillic {
		return languageFolderHelp
	}
	if i.Fonts {
		return "В Override есть файлы шрифтов. Вместе с ними включаются и другие замены."
	}
	return "Шрифтов диалога в Override не видно. Они могут быть в архивах игры."
}

func hasMedia(dir string, depth int, suffixes ...string) bool {
	files, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, entry := range files {
		if entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		if entry.IsDir() {
			if depth > 0 && hasMedia(filepath.Join(dir, entry.Name()), depth-1, suffixes...) {
				return true
			}
			continue
		}
		for _, ext := range suffixes {
			if strings.EqualFold(filepath.Ext(entry.Name()), ext) {
				return true
			}
		}
	}
	return false
}
func (i languageInfo) summary() string {
	text := "Кириллица не обнаружена"
	if i.SampleLimited {
		text = "Язык не определён · слишком большой объём текста"
	} else if i.Cyrillic {
		text = "Кириллица · Windows-1251"
	} else if i.UTF8 {
		text = "Похоже на UTF-8. KJK ожидает Windows-1251"
	}
	if i.Voice {
		text += "    /    Есть звук"
	}
	if i.Movies {
		text += "    /    Есть ролики"
	}
	return text
}
