package compare

import (
	"errors"
	"strings"
)

// Subject selects a staged portrait. The zero value keeps the original
// Trask comparison and both catalog uniform previews unchanged.
type Subject uint8

const (
	Trask Subject = iota
	Carth
	PFHC01
	PMHB05
	PFHA01
	CarthHair // Original K1 geometry with only the stock hair maps.
)

func (cfg Config) portraitModels() (body, head string) {
	if cfg.Subject == Carth {
		return "p_carthbb", "p_carthh"
	}
	if player, ok := cfg.Subject.playerHead(); ok {
		return player.body, player.head
	}
	return cfg.Uniform.body(), cfg.Uniform.head()
}

// Only the head and its diffuse texture (including an optional TXI) are
// staged. Keep Carth's stock body and skip masks, material maps and profiles.
type carthInventory struct {
	mdl, mdx, texture, txi int
}

func (c *carthInventory) add(name string) bool {
	switch name {
	case "p_carthh.mdl":
		c.mdl++
	case "p_carthh.mdx":
		c.mdx++
	case "p_carthh01.tga", "p_carthh01.tpc":
		c.texture++
	case "p_carthh01.txi":
		c.txi++
	default:
		return false
	}
	return true
}

func (c carthInventory) complete() bool {
	return c.mdl == 1 && c.mdx == 1 && c.texture == 1 && c.txi <= 1
}

// CarthAvailable checks basenames from the launcher's inventory without
// reading files. Run verifies the selected source, sizes and hashes.
func CarthAvailable(names []string) bool {
	var c carthInventory
	for _, name := range names {
		c.add(strings.ToLower(name))
	}
	return c.complete()
}

func (c carthInventory) validate(files map[string]asset) error {
	if !c.complete() {
		return errors.New("Для сравнения Карта нужны P_CarthH.mdl, P_CarthH.mdx и одна текстура P_CarthH01 в формате TGA или TPC.")
	}
	source := files["p_carthh.mdl"].Source
	switch source {
	case "carth", "party", "redrob":
	default:
		return errors.New("Неизвестный источник модели Карта.")
	}
	for _, f := range files {
		if f.Source != source {
			return errors.New("Выберите модель и текстуру головы Карта из одного комплекта.")
		}
	}
	return nil
}
