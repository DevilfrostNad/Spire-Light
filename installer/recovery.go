package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Only in-place upgrades of a managed App use this journal. The directory
// itself is the pending marker and holds the originals. Publish it atomically
// before moving anything. The last rename (new App into place) commits the
// upgrade, including when reinstalling the same version.
const pendingUpgrade = ".spire-upgrade.pending"
const upgradePlan = "plan.json"

type upgradePart struct {
	Path, Before, After string
}
type upgradeJournal struct {
	Schema int
	Parts  []upgradePart
}

func (j upgradeJournal) valid() bool {
	n := len(j.Parts)
	if j.Schema != 1 || n < 2 || n > 4 || j.Parts[0].Path != profilePath || j.Parts[n-1].Path != "App" {
		return false
	}
	seen := map[string]bool{}
	for _, p := range j.Parts {
		switch p.Path {
		case "App", profilePath, configPath, prefsPath:
		default:
			return false
		}
		if seen[p.Path] {
			return false
		}
		seen[p.Path] = true
		if p.Path == "App" && p.Before == "" || p.Path == configPath && p.Before != "" {
			return false
		}
		if _, err := hex.DecodeString(p.After); err != nil || len(p.After) != 64 {
			return false
		}
		if p.Before != "" {
			if _, err := hex.DecodeString(p.Before); err != nil || len(p.Before) != 64 {
				return false
			}
		}
	}
	return true
}

// An App is identified by its inventory record. Recheck the contents before
// recovery too. User files have independent hashes and may have been absent.
func upgradeDigest(root, part string, verify bool) (string, error) {
	if err := plain(root, part); err != nil {
		return "", err
	}
	st, err := os.Lstat(filepath.Join(root, part))
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if part == "App" {
		if !st.IsDir() {
			return "", fmt.Errorf("Проверьте папку App.")
		}
		if verify {
			record, err := readRecord(root)
			if err != nil {
				return "", err
			}
			files, err := inventory(filepath.Join(root, "App"))
			if err != nil {
				return "", err
			}
			if len(files) != len(record.Files) {
				return "", fmt.Errorf("Неполная папка App.")
			}
			for key, sum := range files {
				if record.Files[key] != sum {
					return "", fmt.Errorf("Файл App изменён. %s", key)
				}
			}
			if err = trusted(root, record); err != nil {
				return "", err
			}
		}
		part = recordPath
		if err := plain(root, part); err != nil {
			return "", err
		}
		st, err = os.Lstat(filepath.Join(root, part))
		if err != nil {
			return "", err
		}
	}
	if !st.Mode().IsRegular() {
		return "", fmt.Errorf("Нужен обычный файл. %s", part)
	}
	return fileDigest(filepath.Join(root, part))
}

func stageUpgradeJournal(root, stage string, parts []string) (string, error) {
	j := upgradeJournal{Schema: 1}
	for _, part := range parts {
		before, err := upgradeDigest(root, part, false)
		if err != nil {
			return "", err
		}
		after, err := upgradeDigest(stage, part, false)
		if err != nil {
			return "", err
		}
		j.Parts = append(j.Parts, upgradePart{part, before, after})
	}
	if !j.valid() {
		return "", fmt.Errorf("Не удалось проверить план обновления.")
	}
	tmp, err := os.MkdirTemp(root, ".previous-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	data, err := json.Marshal(j)
	if err != nil {
		return "", err
	}
	if err = save(tmp, upgradePlan, data); err != nil {
		return "", err
	}
	backup := filepath.Join(root, pendingUpgrade)
	if err = moveVacant(tmp, backup); err != nil {
		return "", err
	}
	return backup, nil
}

// Move the marker away before any cleanup. After a restart, keep the entire
// directory (including staged replacements) for inspection, never delete it.
func retireUpgrade(root, backup string, keep bool) error {
	archive, err := os.MkdirTemp(root, ".previous-")
	if err != nil {
		return err
	}
	if err = moveVacant(backup, filepath.Join(archive, "upgrade")); err != nil {
		os.Remove(archive)
		return err
	}
	if keep {
		return nil
	}
	return os.RemoveAll(archive)
}

func recoverUpgrade(root string) error {
	backup := filepath.Join(root, pendingUpgrade)
	if _, err := os.Lstat(backup); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	if err := realDir(root); err != nil {
		return err
	}
	if err := realDir(backup); err != nil {
		return err
	}
	if err := plain(root, playerPath); err != nil {
		return err
	}
	if running(filepath.Join(root, playerPath)) {
		return errPlayerBusy
	}
	if err := resumeUpgrade(root, backup); err != nil {
		return fmt.Errorf("Обновление прервано. Проверьте копии в %s. %w", backup, err)
	}
	return nil
}

func resumeUpgrade(root, backup string) error {
	invalid := fmt.Errorf("Не удалось проверить данные восстановления.")
	path := filepath.Join(backup, upgradePlan)
	st, err := os.Lstat(path)
	if err != nil || reparse(st) || !st.Mode().IsRegular() || st.Size() > 4096 {
		return invalid
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var j upgradeJournal
	d := json.NewDecoder(strings.NewReader(string(data)))
	d.DisallowUnknownFields()
	if !json.Valid(data) || d.Decode(&j) != nil || !j.valid() {
		return invalid
	}

	// Inspect every part before the first move. Having both App directories
	// means the last rename succeeded. Otherwise roll the old files back.
	type restore struct {
		part        upgradePart
		live, saved string
	}
	rows := make([]restore, 0, len(j.Parts))
	for _, p := range j.Parts {
		live, err := upgradeDigest(root, p.Path, true)
		if err != nil {
			return err
		}
		saved, err := upgradeDigest(backup, p.Path, true)
		if err != nil {
			return err
		}
		if saved != "" && saved != p.Before {
			return invalid
		}
		rows = append(rows, restore{p, live, saved})
	}
	app := rows[len(rows)-1]
	if app.live != "" && app.saved != "" {
		for _, r := range rows {
			if r.live != r.part.After || r.saved != r.part.Before {
				return invalid
			}
		}
		return retireUpgrade(root, backup, true)
	}
	for _, r := range rows {
		p := r.part
		if r.live == p.Before {
			continue
		}
		if r.saved != p.Before || (r.live != "" && (p.Path == "App" || r.live != p.After)) {
			return fmt.Errorf("Изменился файл %s. Он сохранён.", p.Path)
		}
		if r.live != "" {
			rel := "interrupted/" + p.Path
			if err := plain(backup, rel); err != nil {
				return err
			}
			if _, err := os.Lstat(filepath.Join(backup, rel)); !os.IsNotExist(err) {
				return invalid
			}
		}
	}
	for _, r := range rows {
		p := r.part
		if r.live == p.Before {
			continue
		}
		dst := filepath.Join(root, p.Path)
		if r.live != "" {
			saved := filepath.Join(backup, "interrupted", p.Path)
			if err := os.MkdirAll(filepath.Dir(saved), 0700); err != nil {
				return err
			}
			now, err := upgradeDigest(root, p.Path, false)
			if err != nil || now != p.After {
				return invalid
			}
			if err := moveVacant(dst, saved); err != nil {
				return err
			}
		}
		if r.saved != "" {
			if err := moveVacant(filepath.Join(backup, p.Path), dst); err != nil {
				return err
			}
		}
	}
	return retireUpgrade(root, backup, true)
}
