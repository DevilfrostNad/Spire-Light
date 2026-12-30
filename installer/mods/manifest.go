package mods

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	modID       = regexp.MustCompile(`^[a-z0-9_](?:[a-z0-9._-]{0,62}[a-z0-9_])?$`)
	licenseName = regexp.MustCompile(`^[A-Za-z0-9+.-]{1,64}$`)
	repository  = regexp.MustCompile(`^https://[a-zA-Z0-9_~%-]+(?:\.[a-zA-Z0-9_~%-]+)+(?:[/:][a-zA-Z0-9_./~%:-]*)?$`)
	ifaceName   = regexp.MustCompile(`^[a-z0-9_-]{1,32}\.[a-z0-9_-]{1,32}$`)
)

func display(s string, limit int) bool {
	return s != "" && s == strings.TrimSpace(s) && len(s) <= limit &&
		strings.IndexFunc(s, func(r rune) bool { return !unicode.IsPrint(r) }) == -1
}

func validEntry(row Entry) bool {
	switch row.ID {
	case "install", "override", "workshop", "spire-light":
		return false
	}
	return modID.MatchString(row.ID) && component(row.ID) && !strings.HasPrefix(row.ID, "spire-light-") &&
		display(row.Name, 512) && display(row.Version, 128)
}

// Only the non-executable Tier 1 subset of KJK's manifest format is accepted.
// Support bare keys, ordinary quoted strings, booleans and arrays of strings.
// Keep the original mod.toml bytes for KJK's dependency and capability checks.
func metadata(raw []byte) (Entry, error) {
	var row Entry
	if !utf8.Valid(raw) {
		return row, errors.New("Для mod.toml требуется UTF-8.")
	}
	text := strings.TrimPrefix(string(raw), "\ufeff")
	lines := strings.Split(text, "\n")
	section := ""
	values := map[string]string{}
	seen := map[string]bool{}
	for i := 0; i < len(lines); i++ {
		line := withoutComment(lines[i])
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.TrimSpace(line[1 : len(line)-1])
			switch section {
			case "mod", "capabilities", "requires", "order":
			default:
				return row, fmt.Errorf("Раздел mod.toml в строке %d не поддерживается. Нужен мод данных уровня 1.", i+1)
			}
			if seen[section] {
				return row, fmt.Errorf("Повтор раздела [%s] в mod.toml.", section)
			}
			seen[section] = true
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		field := section + "." + strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if !ok || seen[field] || section == "" {
			return row, fmt.Errorf("Некорректная запись mod.toml в строке %d.", i+1)
		}
		seen[field] = true
		if strings.HasPrefix(value, "[") && !strings.HasSuffix(value, "]") {
			var b strings.Builder
			b.WriteString(value)
			for i+1 < len(lines) {
				i++
				next := withoutComment(lines[i])
				b.WriteByte(' ')
				b.WriteString(next)
				if strings.HasSuffix(next, "]") {
					break
				}
			}
			value = b.String()
		}
		parsed, ok := fieldValue(field, value)
		if !ok {
			return row, fmt.Errorf("Недопустимый параметр mod.toml в строке %d. Нужен мод K1 только с данными.", i+1)
		}
		values[field] = parsed
	}
	if values["mod.game"] != "k1" {
		return row, errors.New("В mod.toml требуется game = \"k1\" для первой KOTOR.")
	}
	switch values["mod.engine_api"] {
	case "0.1", "0.2", "0.3":
		for _, k := range []string{"areas", "lighting", "maps"} {
			if values["capabilities."+k] == "true" {
				return row, errors.New("Для этого набора нужен engine_api 0.4.")
			}
		}
	case "0.4":
	default:
		return row, errors.New("Укажите мод для KJK с engine_api от 0.1 до 0.4.")
	}
	row = Entry{ID: strings.ToLower(values["mod.id"]), Name: values["mod.name"], Version: values["mod.version"], Enabled: true}
	if !validEntry(row) {
		return Entry{}, errors.New("Проверьте id, name и version в mod.toml. Имена профиля и пакетов Spire Light зарезервированы.")
	}
	return row, nil
}

func fieldValue(field, value string) (string, bool) {
	switch field {
	case "mod.id", "mod.name", "mod.version", "mod.game", "mod.engine_api", "mod.description", "mod.license", "mod.repository":
		s, tail, ok := takeString(value)
		if !ok || tail != "" {
			return "", false
		}
		if field == "mod.id" && strings.IndexFunc(s, func(r rune) bool { return r > 127 || unicode.IsControl(r) }) >= 0 {
			return "", false
		}
		if field == "mod.license" && (!licenseName.MatchString(s) || strings.IndexFunc(s, unicode.IsLetter) < 0) {
			return "", false
		}
		if field == "mod.repository" && (len(s) > 200 || !repository.MatchString(s)) {
			return "", false
		}
		return strings.TrimSpace(s), true
	case "mod.tier":
		return value, value == "1"
	case "mod.schema_version":
		n, err := strconv.ParseUint(value, 10, 32)
		return value, err == nil && n < 0xffffffff && strconv.FormatUint(n, 10) == value
	case "mod.redistributable", "capabilities.ui", "capabilities.assets", "capabilities.areas", "capabilities.lighting", "capabilities.maps",
		"capabilities.rules", "capabilities.records", "capabilities.powers", "capabilities.styles":
		return value, value == "true" || value == "false"
	case "capabilities.wasm", "capabilities.view_wasm", "capabilities.scripts", "capabilities.tsl_patch",
		"capabilities.inputs", "capabilities.components", "capabilities.view_look_steer",
		"capabilities.kv", "capabilities.sim_replace", "capabilities.ja_assets":
		return value, value == "false"
	case "mod.authors", "requires.mods", "requires.games", "requires.conflicts", "requires.interfaces",
		"order.after", "order.before", "order.optional_after":
		if len(value) < 2 || value[0] != '[' || value[len(value)-1] != ']' {
			return "", false
		}
		tail := strings.TrimSpace(value[1 : len(value)-1])
		for tail != "" {
			item, rest, ok := takeString(tail)
			if !ok || !arrayItem(field, item) {
				return "", false
			}
			if rest == "" {
				break
			}
			if rest[0] != ',' {
				return "", false
			}
			tail = strings.TrimSpace(rest[1:])
		}
		return value, true
	}
	return "", false
}

func arrayItem(field, item string) bool {
	if field == "mod.authors" {
		return true
	}
	if strings.IndexFunc(item, func(r rune) bool { return r > 127 }) >= 0 {
		return false
	}
	s := strings.ToLower(strings.TrimSpace(item))
	switch field {
	case "requires.games":
		return s == "k1" || s == "tsl" || s == "ja"
	case "requires.interfaces":
		name, version, _ := strings.Cut(s, "@")
		n, err := strconv.ParseUint(version, 10, 32)
		return err == nil && n > 0 && ifaceName.MatchString(name)
	default:
		return modID.MatchString(s)
	}
}

func withoutComment(s string) string {
	var q byte
	for i := 0; i < len(s); i++ {
		if q != 0 {
			if q == '"' && s[i] == '\\' {
				i++
				continue
			}
			if q == s[i] {
				q = 0
			}
		} else if s[i] == '#' {
			return strings.TrimSpace(s[:i])
		} else if s[i] == '"' || s[i] == '\'' {
			q = s[i]
		}
	}
	return strings.TrimSpace(s)
}

func takeString(s string) (string, string, bool) {
	if len(s) < 2 || (s[0] != '"' && s[0] != '\'') {
		return "", "", false
	}
	for i := 1; i < len(s); i++ {
		if (s[i] < 32 && s[i] != '\t') || s[i] == 127 {
			return "", "", false
		}
		if s[i] == s[0] {
			tail := strings.TrimSpace(s[i+1:])
			if s[0] == '\'' {
				return s[1:i], tail, true
			}
			text, err := strconv.Unquote(s[:i+1])
			return text, tail, err == nil
		}
		if s[0] == '"' && s[i] == '\\' {
			i++
			if i >= len(s) || !strings.ContainsRune("btnfr\"\\uU", rune(s[i])) {
				return "", "", false
			}
		}
	}
	return "", "", false
}
