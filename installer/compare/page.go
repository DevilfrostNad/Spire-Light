package compare

import (
	_ "embed"
	"encoding/base64"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

//go:embed portrait.html
var template string

// KJK can refine other actors in this scene. The positive vertex count
// must belong to the exact model and pass, in the same log record.
var (
	headDetail = regexp.MustCompile(`(?im)\bSpire Light detail n_traskh kind=Head added=[1-9]\d*[ \t]*\r?$`)
	bodyDetail = regexp.MustCompile(`(?im)\bSpire Light detail n_repsold kind=Body added=[1-9]\d*[ \t]*\r?$`)
)

type detail struct{ head, body bool }

func (d *detail) observe(data []byte) {
	d.head = d.head || headDetail.Match(data)
	d.body = d.body || bodyDetail.Match(data)
}

func (d detail) report() string {
	var parts []string
	if d.head {
		parts = append(parts, "головы Траска (N_TraskH)")
	}
	if d.body {
		parts = append(parts, "формы Республики (N_RepSold)")
	}
	if len(parts) == 0 {
		return "В журнале KJK нет подтверждения детализации головы Траска или формы Республики."
	}
	return "KJK подтвердил детализацию " + strings.Join(parts, " и ") + "."
}

// Restrict both the model and material. Never copy a mesh name or a log
// line into the HTML, since these can contain text from local mods.
var materialLine = regexp.MustCompile(`(?i)Spire Light portrait (n_traskh|n_repsold)/[^\r\n]{1,128}? material=(skin|eyes|hair|mask|cloth)\b`)

type materials struct {
	skin, eyes, hair, mask, cloth bool
}

func (m *materials) observe(data []byte) {
	for _, match := range materialLine.FindAllSubmatch(data, -1) {
		switch strings.ToLower(string(match[1]) + "/" + string(match[2])) {
		case "n_traskh/skin":
			m.skin = true
		case "n_traskh/eyes":
			m.eyes = true
		case "n_traskh/hair":
			m.hair = true
		case "n_traskh/mask":
			m.mask = true
		case "n_repsold/cloth":
			m.cloth = true
		}
	}
}

func (m materials) report() string {
	var head, groups []string
	for _, part := range []struct {
		present bool
		name    string
	}{{m.skin, "кожа"}, {m.eyes, "глаза"}, {m.hair, "волосы"}, {m.mask, "RGB-маска"}} {
		if part.present {
			head = append(head, part.name)
		}
	}
	if len(head) > 0 {
		groups = append(groups, "Голова Траска (N_TraskH) — "+strings.Join(head, ", ")+".")
	}
	if m.cloth {
		groups = append(groups, "Форма Республики (N_RepSold) — ткань.")
	}
	if len(groups) == 0 {
		return "В журнале KJK нет подтверждения новых материалов Траска."
	}
	return strings.Join(groups, " ") + " KJK распознал эти материалы при загрузке. Видимость изменений оцените по кадрам."
}

// Only static labels, numbers and base64-encoded PNGs and mask reach the page.
func (cfg Config) page(before, after shot, pack bool) []byte {
	var changes, info []string
	player, isPlayer := cfg.Subject.playerHead()
	if isPlayer {
		if cfg.Subject == CarthHair {
			changes = append(changes, "Маска волос и рельеф прядей Карта")
			info = append(info, "На обоих кадрах исходная модель Карта и одинаковое освещение. В кадре «После» маска отделяет волосы от кожи, а карта нормалей задаёт рельеф прядей. Исходная текстура волос, профиль модов и сохранения не менялись.")
		} else {
			changes = append(changes, "Маска волос и рельеф "+player.code())
			info = append(info, "На обоих кадрах одинаковые модель головы, текстура глаз и настройки освещения. В кадре «После» маска отделяет волосы от кожи, а рельеф радужки меняет блик на глазах. Профиль модов и сохранения не менялись.")
		}
		if cfg.Shaders.Face && cfg.Shaders.Masked {
			info = append(info, "Включён свет по маскам.")
		}
	} else if cfg.Subject == Carth && pack {
		changes = append(changes, "Голова Карта из комплекта персонажей")
		info = append(info, "Для кадра «После» выбраны модель P_CarthH и текстура P_CarthH01. На обоих кадрах используется исходная одежда Карта. Сглаживание модели, детализация и материалы портретов отключены.")
	} else if cfg.Uniform != NoUniform && pack {
		changes = append(changes, "Форма Республики · JCarter426")
		info = append(info, "В обоих кадрах одна и та же голова. Сглаживание и детализация модели отключены. Профиль модов не используется.")
	} else if pack {
		changes = append(changes, "Комплект персонажей")
	}
	if cfg.People {
		if after.detail != (detail{}) {
			changes = append(changes, "Персонажи и одежда")
		}
		info = append(info, after.detail.report())
	} else if after.smoothed {
		changes = append(changes, "Сглаживание модели")
	} else if cfg.Geometry {
		changes = append(changes, "Сглаживание не подтверждено")
	}
	if cfg.Portraits && !isPlayer {
		changes = append(changes, "Кожа, глаза и волосы")
		info = append(info, after.materials.report())
		if cfg.Shaders.Face {
			info = append(info, "Для кадра «После» выбрана подсветка лиц. Она действует на кожу и глаза без карт материалов и масок.")
		}
		if cfg.Shaders.Hair && after.materials.hair {
			info = append(info, "Для кадра «После» выбрана подсветка прядей.")
		}
	}
	if cfg.Shaders.Water {
		info = append(info, "Для обоих кадров выбран фильтр преломления на глубине.")
	}
	if cfg.Shaders.ShadowDetail {
		info = append(info, "Для обоих кадров выбраны детали теней с AgX.")
	}
	if cfg.Shaders.Flashes {
		info = append(info, "Для обоих кадров выбрано смягчение ярких вспышек.")
	}
	if cfg.Shaders.Metal {
		info = append(info, "Для обоих кадров выбрана подсветка металла в тени.")
	}
	if cfg.Shaders.Room && cfg.Shaders.Contrast && cfg.Shaders.Midtones {
		info = append(info, "На обоих кадрах выбрана защита глубоких теней в режиме «Полутона».")
	} else if cfg.Shaders.Room && cfg.Shaders.Contrast {
		info = append(info, "На обоих кадрах выбрана защита глубоких теней в режиме «Контраст».")
	} else if cfg.Shaders.Room {
		info = append(info, "На обоих кадрах включена защита глубоких теней при подсветке.")
	}
	if cfg.Shaders.Lightmap {
		info = append(info, "На обоих кадрах включена защита стыков карты освещения.")
	}
	if motion := cfg.Motion.Description(); motion != "" {
		info = append(info, "Движение на обоих кадрах — "+motion+".")
	}
	if edges := cfg.Edges.Description(); edges != "" {
		info = append(info, "На обоих кадрах запрошены фильтры границ — "+edges+".")
	}
	if cfg.MergeTransparency {
		info = append(info, "На обоих кадрах включено объединение прозрачных слоёв.")
	} else if cfg.GuardTransparency {
		info = append(info, "На обоих кадрах запрошена защита раздельных прозрачных слоёв.")
	} else {
		info = append(info, "На обоих кадрах объединение прозрачных слоёв выключено.")
	}
	title, top, bottom, portrait := "Траск Ульго", "Лицо ×2", "Воротник ×2", ""
	if cfg.Subject == Carth {
		title = "Карт Онаси · Carth Onasi"
	} else if isPlayer {
		title = player.title
		if cfg.Subject == CarthHair {
			bottom, portrait = "Пряди ×4", "carth-hair"
		}
	}
	switch cfg.Uniform {
	case MaleUniform:
		title = "Траск Ульго · мужская форма"
	case FemaleUniform:
		title = "Солдат Республики · женская форма"
	}
	if cfg.Uniform != NoUniform {
		top, bottom = "Плечи ×2", "Пояс и обувь ×2"
	}
	count, mask := changedPixels(before.pixels, after.pixels)
	area := portraitArea
	return []byte(strings.NewReplacer(
		"{{title}}", title, "{{top}}", top, "{{bottom}}", bottom, "{{portrait}}", portrait,
		"{{before}}", base64.StdEncoding.EncodeToString(before.png),
		"{{count}}", strconv.Itoa(count),
		"{{region}}", fmt.Sprintf("%d %d %d %d", area.Min.X, area.Min.Y, area.Dx(), area.Dy()),
		"{{mask}}", base64.StdEncoding.EncodeToString(mask),
		"{{after}}", base64.StdEncoding.EncodeToString(after.png),
		"{{materials}}", strings.Join(info, " "),
		"{{changes}}", strings.Join(changes, " · ")).Replace(template))
}
