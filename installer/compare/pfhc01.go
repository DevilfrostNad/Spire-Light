package compare

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"spirelight/mods"
)

// Stage just the two neutral maps from the same generator as the launcher.
// No author files, character pack or installed add-on is required.
func preparePFHC01(ctx context.Context, work string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	dir := filepath.Join(work, "assets", "Override")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return false, err
	}
	mask, normals := mods.PFHC01Maps()
	for name, pixels := range map[string][]byte{"pfhc01_slp.tga": mask, "pfhc01_n.tga": normals} {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		if err := write(filepath.Join(dir, name), pixels); err != nil {
			return false, err
		}
	}
	return true, nil
}

var pfhc01Line = regexp.MustCompile(`(?im)\bSpire Light portrait pfhc01/(head|eyela|eyera) material=(skin|mask|eyes)\b`)

func pfhc01Observed(logs [][]byte, after bool) bool {
	var skin, mask, eyes bool
	for _, log := range logs {
		for _, match := range pfhc01Line.FindAllSubmatch(log, -1) {
			switch strings.ToLower(string(match[1]) + "/" + string(match[2])) {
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
