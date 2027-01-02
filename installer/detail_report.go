package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// KJK 0.26.1 writes a player marker only for a normal windowed session.
// Do not report commands, headless comparisons or an earlier, busier game.
var playerFolder = regexp.MustCompile(`^[0-9]{8}-[0-9]{6}-[0-9]{1,10}$`)
var detailLine = regexp.MustCompile(`(?:^|[ \t])Spire Light detail ([a-zA-Z0-9_]{1,32}) kind=(Head|Body|Weapon|Droid) added=([1-9][0-9]{0,3})[ \t]*$`)
var preservedLine = regexp.MustCompile(`(?:^[ \t]*|(?:^|[ \t])INFO[ \t]+kjk_game::viewer:[ \t]+)Spire Light preserved (head|body|weapon) ([a-zA-Z0-9_]{1,32}) source=external-or-unknown[ \t]*$`)
var plateID = regexp.MustCompile(`^(p[fm]b[c-h][sml]|n_sithsoldr|n_sithsoldier)$`)

const noPlayerLog = "Пока нет журнала игры. Включите детализацию, загрузите сохранение или начните новую игру, затем выйдите в Windows."

func lastDetailReport(root string) (string, error) {
	const logs = "User/logs"
	if err := plain(root, logs); err != nil {
		return "", err
	}
	dirs, err := os.ReadDir(filepath.Join(root, logs))
	if os.IsNotExist(err) {
		return noPlayerLog, nil
	}
	if err != nil {
		return "", err
	}
	for i := len(dirs) - 1; i >= 0; i-- {
		entry := dirs[i]
		if !entry.IsDir() || !playerFolder.MatchString(entry.Name()) {
			continue
		}
		when, err := time.Parse("20060102-150405", entry.Name()[:15])
		if err != nil {
			continue
		}
		dir := logs + "/" + entry.Name()
		if err := plain(root, dir+"/player"); err != nil {
			return "", err
		}
		marker, err := os.Lstat(filepath.Join(root, dir, "player"))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return "", err
		}
		if !marker.Mode().IsRegular() {
			continue
		}
		path := dir + "/kjk.log"
		if err := plain(root, path); err != nil {
			return "", err
		}
		file := filepath.Join(root, path)
		info, err := os.Lstat(file)
		if os.IsNotExist(err) {
			return "В папке последнего запуска нет журнала KJK.", nil
		}
		if err != nil {
			return "", err
		}
		if !info.Mode().IsRegular() || info.Size() > 64<<20 {
			return "", errors.New("Для отчёта нужен обычный журнал KJK размером до 64 МиБ.")
		}
		f, err := os.Open(file)
		if err != nil {
			return "", err
		}
		defer f.Close()
		if current, e := f.Stat(); e != nil || !os.SameFile(info, current) {
			return "", errors.New("Во время проверки журнал изменился.")
		}
		return readDetailReport(io.LimitReader(f, info.Size()), when)
	}
	return noPlayerLog, nil
}

type detailCount struct {
	label   string
	limit   int
	models  map[string]bool
	peak    int
	example string
}

// Only short ASCII identifiers and checked counts reach this dialog.
// A preserved head logs the internal name, a body or weapon the resource.
// "body" alone cannot establish clothing, armour or a droid.
func readDetailReport(r io.Reader, start time.Time) (string, error) {
	var rows = []*detailCount{
		{label: "Головы", limit: 5120},
		{label: "Одежда", limit: 3072},
		{label: "Броня", limit: 2048},
		{label: "Оружие", limit: 768},
		{label: "Дроиды", limit: 2048},
	}
	kept := map[string]*detailCount{
		"head":   {label: "Головы"},
		"body":   {label: "Тела"},
		"weapon": {label: "Оружие"},
	}
	total, preserved := 0, 0
	scanner := bufio.NewScanner(r)
	scanner.Buffer(nil, 1<<20)
	for scanner.Scan() {
		line := scanner.Bytes()
		if !bytes.Contains(line, []byte("Spire Light ")) {
			continue
		}
		var id string
		var row *detailCount
		var n int
		if match := detailLine.FindSubmatch(line); match != nil {
			id = strings.ToLower(string(match[1]))
			switch string(match[2]) {
			case "Head":
				row = rows[0]
			case "Body":
				row = rows[1]
				if plateID.MatchString(id) {
					row = rows[2]
				}
			case "Weapon":
				row = rows[3]
			case "Droid":
				row = rows[4]
			}
			n, _ = strconv.Atoi(string(match[3]))
			if n > row.limit {
				continue
			}
		} else if match := preservedLine.FindSubmatch(line); match != nil {
			row = kept[string(match[1])]
			id = strings.ToLower(string(match[2]))
		} else {
			continue
		}
		if row.models == nil {
			row.models = map[string]bool{}
		}
		if !row.models[id] {
			total++
			if total > 8192 {
				return "", errors.New("В журнале слишком много разных моделей.")
			}
			if n == 0 {
				preserved++
			}
			row.models[id] = true
		}
		if row.example == "" || n > row.peak {
			row.peak = n
			row.example = id
		}
	}
	if scanner.Err() != nil {
		return "", errors.New("Не удалось прочитать журнал KJK полностью.")
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Детализация при запуске %s\n\n", start.Local().Format("02.01.2006 в 15:04"))
	if total == 0 {
		b.WriteString("KJK не подтвердил обработку моделей. Проверьте выбранные группы и загрузите локацию с подходящими моделями. Если журнал не содержит сообщений INFO, результат тоже будет пустым.")
	} else if total == preserved {
		b.WriteString("В журнале нет записей о добавлении вершин.")
	} else {
		for _, row := range rows {
			if row.peak == 0 {
				fmt.Fprintf(&b, "%s — нет данных\n", row.label)
				continue
			}
			fmt.Fprintf(&b, "%s — %d   ·   %s   +%d\n", row.label, len(row.models), row.example, row.peak)
		}
		b.WriteString("\nУказаны число разных моделей в журнале и пример с наибольшим количеством добавленных вершин. Повторные загрузки одной модели учитываются один раз.")
	}
	if preserved > 0 {
		b.WriteString("\n\nМодели без дополнительной детализации\nИсточник внешний или неизвестный. Указаны число разных имён и пример для каждой группы.")
		for _, kind := range []string{"head", "body", "weapon"} {
			if row := kept[kind]; row.example != "" {
				fmt.Fprintf(&b, "\n%s — %d   ·   %s", row.label, len(row.models), row.example)
			}
		}
	}
	return b.String(), nil
}
