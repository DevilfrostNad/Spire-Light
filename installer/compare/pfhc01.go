package compare

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"spirelight/mods"
)

// Keep the staged body, head, labels and map generator together. Both
// materials compare the stock player model against its own neutral maps.
type playerHead struct {
	body, head, title string
	maps              func() ([]byte, []byte)
}

func (s Subject) playerHead() (playerHead, bool) {
	switch s {
	case PFHC01:
		return playerHead{"pfbal", "pfhc01", "Героиня PFHC01", mods.PFHC01Maps}, true
	case PMHB05:
		return playerHead{"pmbbl", "pmhb05", "Герой PMHB05", mods.PMHB05Maps}, true
	default:
		return playerHead{}, false
	}
}

func (p playerHead) code() string { return strings.ToUpper(p.head) }

// Stage just the two neutral maps from the same generator as the launcher.
// No author files, character pack or installed add-on is required.
func (p playerHead) prepare(ctx context.Context, work string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	dir := filepath.Join(work, "assets", "Override")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return false, err
	}
	mask, normals := p.maps()
	for name, pixels := range map[string][]byte{p.head + "_slp.tga": mask, p.head + "_n.tga": normals} {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		if err := write(filepath.Join(dir, name), pixels); err != nil {
			return false, err
		}
	}
	return true, nil
}

var playerMaterialLine = regexp.MustCompile(`(?i)\bSpire Light portrait ([a-z0-9_]{1,16})/(head|eyela|eyera) material=(skin|mask|eyes)\b`)

func (p playerHead) observed(logs [][]byte, after bool) bool {
	var skin, mask, eyes bool
	for _, log := range logs {
		for _, match := range playerMaterialLine.FindAllSubmatch(log, -1) {
			if !strings.EqualFold(string(match[1]), p.head) {
				continue
			}
			switch strings.ToLower(string(match[2]) + "/" + string(match[3])) {
			case "head/skin":
				skin = true
			case "head/mask":
				mask = true
			case "eyela/eyes", "eyera/eyes":
				eyes = true
			}
		}
	}
	return eyes && mask == after && skin != after
}
