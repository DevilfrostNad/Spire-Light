// Package characters assembles a local KOTOR I mod from user-selected files.
// It never downloads, executes or redistributes the source packages.
package characters

import (
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
)

// Source describes one optional input. Version is the expected edition,
// not a claim that the user's files match a published archive.
type Source struct {
	Key, Label, Author, Name, URL, Version string
}

const deadlyStream = "https://deadlystream.com/files/file/"

// Two independent selections from the same upstream release.
func upscaleSource(key, label string) Source {
	return Source{key, label, "redrob41", "4x Upscale+ Character Textures & Model Fixes",
		deadlyStream + "2659-4x-upscale-character-textures-model-fixes/", "0.52.0"}
}

var Sources = []Source{
	{"jc", "Форма Республики", "JCarter426", "JC's Republic Soldier Fix for K1",
		deadlyStream + "1180-jcs-republic-soldier-fix-for-k1/", "1.4.0"},
	upscaleSource("redrob", "Герой и экипаж"),
	{"trask", "Лицо Траска", "K1CP team", "KOTOR 1 Community Patch",
		"https://github.com/KOTORCommunityPatches/K1_Community_Patch", "local"},
	{"carth", "Голова и волосы Карта", "Elayerfawkes45", "Carth head remesh higher poly and retextured (v2)",
		deadlyStream + "2881-carth-head-remesh-higher-poly-and-retextured-v2/", "1.0.0"},
	{"party", "Карт и Бастила", "redrob41", "Party Model fixes and HD Bastila",
		deadlyStream + "1273-party-model-fixes-and-hd-bastila/", "1.0.0"},
	{"dorak", "Мастер Дорак", "Elayerfawkes45", "(Kotor 1) Master Dorak remesh and retextured",
		deadlyStream + "2844-kotor-1-master-dorak-remesh-and-retextured/", "1.0.0"},
	upscaleSource("citizens", "Жители планет"),
	{"gear", "Броня, оружие, дроиды", "Свой набор", "Броня, оружие, дроиды", "", "local"},
}

// All meshes, textures and material sidecars in a family come from the
// first source supplying it. A broken winner must not silently fall back.
type rule struct {
	name      string
	match     *regexp.Regexp
	providers []string
}

func family(name, stem string, providers ...string) rule {
	textureVariant := `([0-9]{2})?`
	if name == "player_head" {
		textureVariant = `(d[1-3]?)?`
	}
	// Capture the model stem separately from texture variants (e.g. H04,
	// or dark-side stages d1–d3). Legacy bump names remain ordinary resrefs.
	texture := textureVariant + `(_?(b|n|bump)|_rm|_h|_e)?\.(tga|tpc|txi)`
	// The engine recognizes masks only on these exact diffuse variants.
	// Unlike other companions, a mask is RGB(A) TGA without a TXI.
	switch name {
	case "trask":
		texture += `|_slp\.tga`
	case "carth_head":
		texture += `|01_slp\.tga`
	case "bastila_head":
		texture += `|04_slp\.tga`
	case "player_head":
		texture += "|" + textureVariant + `_slp\.tga`
	}
	pattern := "^(" + stem + `)(\.(mdl|mdx)|` + texture + `)$`
	return rule{name, regexp.MustCompile(pattern), providers}
}

// These optional families have only the listed K1 texture variants. Keep the
// model stem in capture 1 so companion validation can locate the matching MDL.
func citizenFamily(name, model, variant string) rule {
	pattern := "^(" + model + `)(?:\.md[lx]|` + variant + `\.(?:tga|tpc|txi))$`
	return rule{name, regexp.MustCompile(pattern), []string{"citizens"}}
}

var rules = []rule{
	family("uniform", "n_repsold(_f)?", "jc", "redrob"),
	family("trask", "n_traskh", "trask", "redrob"),
	family("carth_head", "p_carthh", "carth", "party", "redrob"),
	family("carth_suit", "p_carthbb", "party", "redrob"),
	family("bastila_head", "p_bastilah", "party", "redrob"),
	family("bastila_suit", "p_bastilabb", "party", "redrob"),
	family("cand_head", "p_candh", "redrob"),
	family("cand_suit", "p_candbb", "redrob"),
	family("jolee_head", "p_joleeh", "redrob"),
	family("jolee_suit", "p_joleebb", "redrob"),
	family("juhani_head", "p_juhanih", "redrob"),
	family("juhani_suit", "p_juhanibb", "redrob"),
	family("mission_head", "p_missionh", "redrob"),
	family("mission_suit", "p_missionbb", "redrob"),
	family("dorak", "n_dorakh", "dorak", "redrob"),
	family("player_head", "p[fm]h[abc]0[1-5]", "redrob"),
	family("player_cloth", "p[fm]bb[sml]", "redrob"),
	family("soldier_head", "n_repsold(_f)?h", "redrob"),
	citizenFamily("bith", "n_bith", "01"),
	citizenFamily("selkath", "n_selkath", "0(?:1b?|[23])"),
	citizenFamily("dustil_head", "n_dustilh", "01"),
	citizenFamily("yuthura_head", "n_uthurah", ""),
	gearFamily("armor", armorModels, armorTextures),
	gearFamily("robes", robeModels, robeTextures),
	gearFamily("weapons", weaponNames, weaponNames),
	gearFamily("droids", droidModels, droidTextures),
}

// HeadModel recognises only standalone head meshes in the import catalog.
// The engine still checks the winning MDL and MDX of each placed actor.
func HeadModel(name string) bool {
	name = strings.ToLower(name)
	if !strings.HasSuffix(name, ".mdl") {
		return false
	}
	for _, r := range rules {
		if r.match.MatchString(name) {
			switch r.name {
			case "trask", "carth_head", "bastila_head", "cand_head", "jolee_head",
				"juhani_head", "mission_head", "dorak", "player_head", "soldier_head",
				"dustil_head", "yuthura_head":
				return true
			}
			return false
		}
	}
	return false
}

// K2 textures can have the same resource names as K1 textures. Match
// directory labels, including names such as "KOTOR II" and "Backup 2025".
var excludedSourceFolder = regexp.MustCompile(`(?:^|[^a-z0-9])(?:(?:sw)?k(?:otor)?[ ._-]*(?:2|ii)|tsl(?:rcm)?|sith[ ._-]*lords|old[ ._-]*republic[ ._-]*(?:2|ii)|backups?|uninstall)(?:$|[^a-z0-9])`)

func allowedParent(key, parent string) bool {
	for _, folder := range strings.Split(parent, "/") {
		if folder == "__macosx" || (folder == "tslpatchdata" && key != "trask") {
			return false
		}
		if strings.HasPrefix(folder, ".") || strings.Contains(folder, "reference normal") ||
			strings.Contains(folder, "player clothing") || excludedSourceFolder.MatchString(folder) {
			return false
		}
		if key == "gear" && (gearPatcherFolder.MatchString(folder) || strings.HasSuffix(folder, ".") || strings.HasSuffix(folder, " ")) {
			return false
		}
	}
	return true
}

func classify(key, parent, name string) string {
	// KJK's mod_only_texture resolves companion names in full. Only the
	// base resref is limited to 16 characters, not the appended suffix.
	if len(name) > 16+4 {
		base, ok := companionBase(strings.TrimSuffix(name, path.Ext(name)))
		if !ok || len(base) > 16 {
			return ""
		}
	}
	if !allowedParent(key, parent) {
		return ""
	}
	for _, r := range rules {
		if slices.Contains(r.providers, key) && r.match.MatchString(name) {
			return r.name
		}
	}
	return ""
}

type entries map[string]*entry

func companionBase(stem string) (string, bool) {
	// Only this specific legacy bump name is tied to a diffuse texture.
	if stem == "n_selkath01b" {
		return "n_selkath01", true
	}
	for _, suffix := range []string{"_n", "_rm", "_e", "_h", "_slp"} {
		if base, ok := strings.CutSuffix(stem, suffix); ok {
			return base, true
		}
	}
	return "", false
}

func (files entries) image(stem string) *entry {
	if file := files[stem+".tpc"]; file != nil {
		return file
	}
	return files[stem+".tga"]
}

func (files entries) texture(stem string) bool {
	return files.image(stem) != nil
}

func (files entries) validate(key string, family rule) error {
	parents := map[string]string{}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		ext := path.Ext(name)
		stem := strings.TrimSuffix(name, ext)
		switch ext {
		case ".mdl", ".mdx":
			model, data := files[stem+".mdl"], files[stem+".mdx"]
			if model == nil || data == nil || model.parent != data.parent {
				return fmt.Errorf("Для %s нужны оба файла MDL и MDX в одной папке.", stem)
			}
		case ".tga":
			if files[stem+".tpc"] != nil {
				return fmt.Errorf("Выберите один вариант текстуры %s — TGA или TPC.", stem)
			}
		case ".txi":
			if image := files.image(stem); image == nil || image.parent != files[name].parent {
				return fmt.Errorf("У файла TXI %s нет соответствующей текстуры в той же папке.", name)
			}
		}
		if key == "gear" {
			root := gearRoot(family.name, stem)
			if parent, ok := parents[root]; ok && parent != files[name].parent {
				return fmt.Errorf("Файлы для %s лежат в разных папках. Выберите один вариант модели и её текстур.", root)
			}
			parents[root] = files[name].parent
		}
		if base, ok := companionBase(stem); ok {
			if stem == base+"_slp" && files.texture(base+"_rm") {
				return fmt.Errorf("Для %s выберите что-то одно — маску _slp.tga или карту _rm. Уберите второй файл из папки импорта.", base)
			}
			// This group already belongs to one source. Require an exact
			// texture variant and, if supplied, its own model from that set.
			parent := files[name].parent
			if image := files.image(base); image == nil || image.parent != parent {
				return fmt.Errorf("Для карты %s нужна базовая текстура %s.tga или %s.tpc в той же папке. Выберите текстуру из того же комплекта.", name, base, base)
			}
			if key != "gear" {
				model := family.match.FindStringSubmatch(name)[1]
				if mdl := files[model+".mdl"]; mdl != nil && mdl.parent != parent {
					return fmt.Errorf("Карта %s и модель %s лежат в разных папках. Выберите один вариант.", name, model)
				}
			}
		}
	}
	switch {
	case key == "jc" && (files["n_repsold.mdl"] == nil || files["n_repsold_f.mdl"] == nil || !files.texture("n_repsold_f01")):
		return fmt.Errorf("Для формы JC выберите весь Override с обеими моделями и текстурой N_RepSold_F01.")
	case key == "trask" && files["n_traskh.mdl"] == nil:
		return fmt.Errorf("Для Траска нужна пара N_TraskH.mdl и N_TraskH.mdx.")
	case key == "dorak" && files["n_dorakh.mdl"] == nil:
		return fmt.Errorf("Для Дорака нужна пара N_DorakH.mdl и N_DorakH.mdx.")
	case key == "carth" && (files["p_carthh.mdl"] == nil || !files.texture("p_carthh01")):
		return fmt.Errorf("Для Карта нужны P_CarthH.mdl, P_CarthH.mdx и текстура P_CarthH01.")
	case key == "party" && family.name == "bastila_head" && (files["p_bastilah.mdl"] == nil || !files.texture("p_bastilah04")):
		return fmt.Errorf("Для Бастилы выберите модель и текстуру P_BastilaH04 из одного комплекта.")
	}
	return nil
}

type decision struct {
	Family   string              `json:"family"`
	Winner   string              `json:"winner"`
	Excluded map[string][]string `json:"excluded"`
}

// Families are grouped by their key and then by provider.
type inventory map[string]map[string]entries

func (available inventory) choose(catalog map[string]Source, progress func(string)) (entries, []decision, error) {
	selected := entries{}
	var decisions []decision
	for _, r := range rules {
		d := decision{Family: r.name, Excluded: map[string][]string{}}
		for _, key := range r.providers {
			files := available[r.name][key]
			if len(files) == 0 {
				continue
			}
			if d.Winner != "" {
				d.Excluded[key] = slices.Sorted(maps.Keys(files))
				continue
			}
			if err := files.validate(key, r); err != nil {
				return nil, nil, err
			}
			maps.Copy(selected, files)
			d.Winner = key
		}
		if d.Winner != "" {
			decisions = append(decisions, d)
			if len(d.Excluded) != 0 {
				selected := catalog[d.Winner]
				progress(fmt.Sprintf("При совпадении выбран комплект «%s» (%s).", selected.Label, selected.Author))
			}
		}
	}
	return selected, decisions, nil
}
