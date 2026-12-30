package compare

import (
	_ "embed"
	"encoding/base64"
	"regexp"
	"strings"
)

//go:embed portrait.html
var template string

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

// Only static labels and newly encoded, base64 PNGs reach the page.
func (cfg Config) page(before []byte, after shot, pack bool) []byte {
	var changes []string
	if pack {
		changes = append(changes, "Комплект персонажей")
	}
	if after.smoothed {
		changes = append(changes, "Сглаживание модели")
	} else if cfg.Geometry {
		changes = append(changes, "Сглаживание не подтверждено")
	}
	info := ""
	if cfg.Portraits {
		changes = append(changes, "Кожа, глаза и волосы")
		info = after.materials.report()
	}
	return []byte(strings.NewReplacer(
		"{{before}}", base64.StdEncoding.EncodeToString(before),
		"{{after}}", base64.StdEncoding.EncodeToString(after.png),
		"{{materials}}", info,
		"{{changes}}", strings.Join(changes, " · ")).Replace(template))
}
