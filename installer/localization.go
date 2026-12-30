package main

import (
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
	var buf [4096]byte
	for j := int64(0); j < count && info.Samples < 4000; j++ {
		if _, err = f.ReadAt(row[:], 20+40*j); err != nil {
			return info, fail
		}
		off, size := base+int64(u(row[28:])), int64(u(row[32:]))
		if u(row[:])&1 == 0 || size == 0 {
			continue
		}
		if off > st.Size() || size > st.Size()-off {
			return info, fail
		}
		b := buf[:min(size, int64(len(buf)))]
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
	if info.Samples == 0 {
		return info, fail
	}
	info.UTF8 = high > 0 && utf*2 > high
	info.Cyrillic = high > ascii && !info.UTF8
	return info, nil
}
func localization(path, k2 string) (languageInfo, error) {
	if err := discover.Validate(path, k2); err != nil {
		return languageInfo{}, err
	}
	for _, sub := range []string{"", "GameData", "steamassets"} {
		dir := filepath.Join(path, sub)
		tlk := filepath.Join(dir, "dialog.tlk")
		if _, err := os.Stat(tlk); err != nil {
			continue
		}
		info, err := inspectTLK(tlk)
		if err != nil {
			return info, err
		}
		// A directory or voice filename does not prove which actors are heard.
		info.Voice = hasMedia(filepath.Join(dir, "streamwaves"), 2, ".wav", ".mp3")
		info.Movies = hasMedia(filepath.Join(dir, "Movies"), 0, ".bik")
		info.Overrides = hasMedia(filepath.Join(dir, "Override"), 0, ".tga", ".tpc", ".txi", ".dlg", ".wav")
		return info, nil
	}
	return languageInfo{}, fmt.Errorf("Не найдена таблица dialog.tlk в выбранной папке.")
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
	if i.Cyrillic {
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
