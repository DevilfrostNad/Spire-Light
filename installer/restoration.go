package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"spirelight/discover"
	"spirelight/mods"
)

const k1rSaves = "User/saves-k1r"

// Never point a restored campaign at the base game, translation or launcher.
// Resolve existing aliases before comparing a parent and its descendants.
func overlap(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	if x, err := destination(a); err == nil {
		a = x
	}
	if x, err := destination(b); err == nil {
		b = x
	}
	return within(a, b) || within(b, a)
}

// A partial K1R install can stall the Taris swoop race. Check known signals
// from KJK docs/SCRIPTS.md and docs/VANILLA-SAVES.md, not the directory name.
// These checks cannot prove that all of TSLPatcher's edits were successful.
func (s session) checkK1R(path string) error {
	if err := discover.Validate(path, s.base.K2); err != nil {
		return err
	}
	for _, other := range []string{s.base.K1, s.base.K2, s.p.RussianK1, s.root} {
		if overlap(path, other) {
			return errors.New("Для K1R выберите отдельную копию KOTOR I без русификатора и других сюжетных модов.")
		}
	}
	dir := path
	for _, sub := range []string{"", "GameData", "steamassets"} {
		p := filepath.Join(path, sub)
		if _, err := os.Stat(filepath.Join(p, "chitin.key")); err == nil {
			dir = p
			break
		}
	}
	info, err := inspectTLK(filepath.Join(dir, "dialog.tlk"))
	if err != nil {
		return err
	}
	if info.Cyrillic || info.UTF8 {
		return errors.New("В dialog.tlk найдена кириллица. Совместимость с переводом не проверена. Выберите отдельную английскую копию с K1R.")
	}
	const table = "Override/globalcat.2da"
	if err := plain(dir, table); err != nil {
		return err
	}
	f, err := os.Open(filepath.Join(dir, table))
	if err != nil {
		return errors.New("Нет Override/globalcat.2da. Установите K1R целиком в отдельную копию игры.")
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() > 8<<20 {
		return errors.New("Проверьте размер и формат globalcat.2da.")
	}
	raw, err := io.ReadAll(io.LimitReader(f, 8<<20))
	if err != nil {
		return err
	}
	if err := validateK1RTable(raw); err != nil {
		return err
	}
	// The Pazaak tournament is optional. Do not require its module alone.
	for _, id := range []string{"tar_m03ac", "stunt_56b", "k1r_paztourney"} {
		for _, ext := range []string{".mod", ".rim"} {
			name := "modules/" + id + ext
			if err := plain(dir, name); err != nil {
				return err
			}
			ok, err := restoredModule(filepath.Join(dir, name))
			if err != nil {
				return err
			}
			if ok {
				return nil
			}
		}
	}
	return errors.New("В modules нет дополнительных локаций K1R. Проверьте установку основного компонента мода.")
}

func restoredModule(path string) (bool, error) {
	st, err := os.Stat(path)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !st.Mode().IsRegular() || st.Size() < 120 {
		return false, fmt.Errorf("Повреждён модуль %s.", filepath.Base(path))
	}
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	var header [8]byte
	if _, err := io.ReadFull(f, header[:]); err != nil {
		return false, err
	}
	switch string(header[:]) {
	case "MOD V1.0", "ERF V1.0", "RIM V1.0":
		return true, nil
	}
	return false, fmt.Errorf("Неизвестный формат модуля %s.", filepath.Base(path))
}

// Reject a second global table even if the user's addon came from outside
// the curated list. A layer after Override would hide the K1R globals.
func (s session) prepareK1R() error {
	if err := s.checkK1R(s.p.K1RPath); err != nil {
		return err
	}
	if err := mods.CheckRestoration(s.root); err != nil {
		return err
	}
	if err := plain(s.root, k1rSaves); err != nil {
		return err
	}
	saveDir := filepath.Join(s.root, k1rSaves)
	if err := os.MkdirAll(saveDir, 0755); err != nil {
		return err
	}
	return nil
}
