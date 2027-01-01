package mods

import (
	"errors"
	"regexp"
	"strings"
)

const cockpitID = "ds-k1-938"
const cockpitTitle = "High Quality Cockpit Skyboxes "

// SHA-256 of the sorted tree from part.transfer, including the generated
// manifest and the author's README. XL mixes RLE and raw images and has
// one smaller face. Do not guess its contents from the resolution.
var cockpitSets = map[string]struct {
	size   int64
	digest string
}{
	"S":  {31668345, "8900962082861845c876245d86534934fd531a7e591de0342679f417190eff30"},
	"M":  {126040185, "f1b173634911268926c0a8c73136e813365601c239cfc5cd274869c2decfce6a"},
	"L":  {283326585, "e6c1c6731435fced0d2df81aee444751966a74c474b23b44ec46673355ce1584"},
	"XL": {416840884, "5002558186c3044268ffc74bdbec289642eaf998d16517d20575640bc76b8d37"},
}

var cockpitPath = regexp.MustCompile(`^(README\.txt|Override/(M12aa_01q\.md[lx]|ebo_(da|ka|ko|ma|sf|ta|un|ya)[bflrt]\.tga))$`)

// Only the four original single-set layouts qualify for manifest creation.
// Leave duplicate checks, sorting and path validation to the common scanner.
func cockpitZIP(parts []part, dirs map[string]bool, total int64) ([]part, error) {
	invalid := errors.New("Не найден mod.toml. Выберите ZIP мода KJK или один исходный ZIP High Quality Cockpit Skyboxes 1.0 (S, M, L или XL).")
	if len(parts) != 43 {
		return nil, invalid
	}
	name, _, _ := strings.Cut(parts[0].name, "/")
	set, ok := cockpitSets[strings.TrimPrefix(name, cockpitTitle)]
	if !strings.HasPrefix(name, cockpitTitle) || !ok || total != set.size {
		return nil, invalid
	}
	for dir := range dirs {
		if dir != name && dir != name+"/Override" {
			return nil, invalid
		}
	}
	for i, p := range parts {
		rel, ok := strings.CutPrefix(p.name, name+"/")
		if !ok || !cockpitPath.MatchString(rel) || p.size <= 0 || p.size > 13<<20 {
			return nil, invalid
		}
		parts[i].name = rel
	}
	return append(parts, legacyManifest(cockpitID, name, "1.0.0", "Sithspecter", "https://deadlystream.com/files/file/938-high-quality-cockpit-skyboxes/")), nil
}

func (item installed) checkCockpit() error {
	if item.ID == cockpitID {
		size, ok := strings.CutPrefix(item.Name, cockpitTitle)
		set, known := cockpitSets[size]
		if !ok || !known || item.Digest != set.digest {
			return errors.New("Не совпадает SHA-256 набора High Quality Cockpit Skyboxes. Выберите исходный ZIP без изменений.")
		}
	}
	return nil
}
