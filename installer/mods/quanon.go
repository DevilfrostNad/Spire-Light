package mods

import (
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
)

const (
	quanonID        = "ds-k1-2073"
	quanonNormalsID = "ds-k1-2073-normals"
	quanonURL       = "https://deadlystream.com/files/file/2073-quanons-ebon-hawk-interior-upscaled-textures/"
	// Digest of the verified main folder including its generated manifest.
	// A KJK folder with the same ID is not a substitute for the paired textures.
	quanonDigest = "3ae920ad26c791e0513dc157929c7340cd47617afb001ebd0e19f00e20b4dbcf"
)

// NormalMaps.7z is a separate, optional download by the same author.
var quanonNormals = textureSet{
	quanonNormalsID, "Quanon's Ebon Hawk Normal Maps", "1.0.0", "Quanon", quanonURL,
	map[string]pinnedFile{
		"leh_blwall04b.tpc":  {349752, "9c779b72277388eeff15a8d99e54ab89b2ed6c9341b93cf36f672853ceb39fa1"},
		"leh_blwall05b.tpc":  {1398328, "ed67fca4c53186f968e2bca74dd3b67b979e8b0add4d7dd99773d999f30e21f8"},
		"leh_blwall05b2.tpc": {1398328, "ed67fca4c53186f968e2bca74dd3b67b979e8b0add4d7dd99773d999f30e21f8"},
		"leh_brwall03b.tpc":  {1398328, "40fd0c38bfe5175512b7b3f59b655a18bd5ccf7d7ed1f4a3639b04353b39251b"},
		"leh_brwall03b2.tpc": {1398328, "40fd0c38bfe5175512b7b3f59b655a18bd5ccf7d7ed1f4a3639b04353b39251b"},
		"leh_eng01b.tpc":     {1398328, "dcc696bca5ee2a181bd408c5ead802f8e6683491f9d36fc3995fd67c9e217ac4"},
		"leh_floor05b.tpc":   {1398328, "be6da66072b311ecfe8b57a0b34ed04a1627a8535dad56449d6abda9991a7bc4"},
		"leh_grwall01b.tpc":  {1398328, "91fd0d4d36bb77d48613a1b042dfefb19470f3c2326ad3cb2b3c14b1c7acdabe"},
		"leh_pipewallb.tpc":  {349752, "1243619723b665ce2d06b79455032711fe40ef2a1bffec9dc617c4b087250866"},
		"leh_wall01b.tpc":    {1398328, "a886f5d397da2d3061ba495356a962a1ba54e091eb09dc90a85e94e6c500d10d"},
		"leh_wall01b2.tpc":   {1398328, "a886f5d397da2d3061ba495356a962a1ba54e091eb09dc90a85e94e6c500d10d"},
		"leh_wall02b.tpc":    {1398328, "2de3036a874dee93e9a626f12dae4daa5e2c1d19fef6f00b729a8ffebd4457eb"},
		"leh_wall02b2.tpc":   {1398328, "2de3036a874dee93e9a626f12dae4daa5e2c1d19fef6f00b729a8ffebd4457eb"},
		"leh_wall03b.tpc":    {1398328, "5ddce10de95760e86e9b9a80502b888ae4888abb040358c467638588636ad727"},
		"leh_wall03b2.tpc":   {1398328, "5ddce10de95760e86e9b9a80502b888ae4888abb040358c467638588636ad727"},
	},
}

func hasQuanonNormal(stem string) bool {
	_, ok := quanonNormals.files[stem+"b.tpc"]
	return ok && stem != "leh_wall01"
}

// Only bind normals with a matching diffuse in the main release. KJK
// discovers these by the _n suffix. No image or TXI data is rewritten.
func quanonParts(parts []part) ([]part, error) {
	out := []part{parts[0]}
	for _, p := range parts[1:] {
		stem, ok := strings.CutSuffix(p.name, "b.tpc")
		if !ok || !hasQuanonNormal(strings.TrimPrefix(stem, "Override/")) {
			// Five byte-identical b2 copies and the unpaired wall01. Verify
			// these too, without including them in the installed tree digest.
			if err := p.transfer("", io.Discard, nil, nil); err != nil {
				return nil, err
			}
			continue
		}
		p.name = stem + "_n.tpc"
		out = append(out, p)
	}
	return out, nil
}

// Apply a session-only pause before resolving any layers. Never persist
// the pause in the user's list or named profiles. LayersWithStock still
// verifies the complete contents of each active package before launch.
func (c catalog) resolveQuanon(dir string, full bool) (catalog, string, error) {
	n := c.find(quanonNormalsID)
	if n < 0 || !c.Items[n].active(full) {
		return c, "", nil
	}
	pause := func(reason string) (catalog, string, error) {
		c.Items = slices.Clone(c.Items)
		c.Items[n].Enabled = false
		return c, "Рельеф Quanon приостановлен. " + reason, nil
	}
	base := c.find(quanonID)
	if base < 0 || !c.Items[base].active(full) || c.Items[base].Digest != quanonDigest {
		return pause("Нужен включённый исходный интерьер Quanon 1.0.0.")
	}
	for i, item := range c.Items {
		if i == n || i == base || !item.active(full) {
			continue
		}
		files, err := scanResources(filepath.Join(dir, item.ID), true)
		if err != nil {
			return catalog{}, "", err
		}
		for _, file := range files {
			stem, ok := strings.CutSuffix(overrideKey(file.target), ".texture")
			if !ok {
				continue
			}
			stem = strings.TrimSuffix(stem, "_n")
			if hasQuanonNormal(stem) {
				return pause(fmt.Sprintf("Пакет %s заменяет %.64s.", item.ID, file.source))
			}
		}
	}
	return c, "Рельеф Quanon включён. Для него нужны улучшенное освещение и PBR.", nil
}
