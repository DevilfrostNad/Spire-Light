package mods

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	CharactersID = "spire-light-characters"
	protocolID   = "ds-k1-2056"
	// Verified flat Protocol Droid HD 1.0.0 import, including its mod.toml.
	// A user package with the same ID may contain other assets.
	protocolDigest = "ab100217f176163a2ebe2eed4c403bdcd6b120812fcf4ccdbc00ae697959c608"
)

// Only the launcher's active character pack can trigger this pause. Never
// reorder two user add-ons, or remove unaffected textures from a layer.
func (c catalog) protocolOverlap(root, dir string, full bool, builtins []Pack) (bool, string, error) {
	n := c.find(protocolID)
	if n < 0 || !c.Items[n].active(full) || c.Items[n].Digest != protocolDigest {
		return false, "", nil
	}
	for _, pack := range builtins {
		if pack.ID != CharactersID {
			continue
		}
		if !filepath.IsLocal(pack.Path) {
			return false, "", fmt.Errorf("Проверьте путь пакета %s.", pack.ID)
		}
		for _, set := range textureSets {
			if set.id != protocolID {
				continue
			}
			pause, note, err := protocolTextures(filepath.Join(root, pack.Path), set.files)
			if err != nil || !pause {
				return false, note, err
			}
			// A stale catalog digest alone cannot confirm the installed
			// copy in either the report or the launch profile.
			if err := verify(dir, c.Items[n]); err != nil {
				return false, "", err
			}
			return true, note, nil
		}
	}
	return false, "", nil
}

// Only hash a complete set of four unambiguous loose TGA candidates.
// TPC (including converted PNG) may have priority over a later TGA.
func protocolTextures(folder string, pins map[string]pinnedFile) (bool, string, error) {
	files, err := scanResources(folder, true)
	if err != nil {
		return false, "", err
	}
	matches := make(map[string]string)
	for _, file := range files {
		name := strings.ToLower(file.target)
		if !strings.HasPrefix(name, "c_drdprot0") {
			continue
		}
		ext := filepath.Ext(name)
		tga := strings.TrimSuffix(name, ext) + ".tga"
		if _, ok := pins[tga]; !ok || (ext != ".tga" && ext != ".tpc") {
			continue
		}
		if _, seen := matches[tga]; seen || ext == ".tpc" {
			matches[tga] = ""
		} else {
			matches[tga] = file.source
		}
	}
	if len(matches) == 0 {
		return false, "", nil
	}
	var shared []string
	for i := 1; i <= 4; i++ {
		stem := fmt.Sprintf("C_DrdProt%02d", i)
		if _, found := matches[strings.ToLower(stem)+".tga"]; found {
			shared = append(shared, stem)
		}
	}
	if len(shared) != 4 {
		return false, "Protocol Droid HD и набор персонажей содержат " + strings.Join(shared, ", ") + ". Порядок загрузки сохранён.", nil
	}
	const note = "Protocol Droid HD и набор персонажей содержат C_DrdProt01–04. Полное совпадение TGA не подтверждено. Порядок загрузки сохранён."
	for _, name := range matches {
		if name == "" {
			return false, note, nil
		}
	}
	// scanResources preserves the file spelling but omits the Override
	// directory from source names. Resolve it also on case-sensitive disks.
	children, err := os.ReadDir(folder)
	if err != nil {
		return false, "", err
	}
	var override string
	for _, child := range children {
		if !strings.EqualFold(child.Name(), "Override") {
			continue
		}
		st, err := child.Info()
		if err != nil || linked(st) || !st.IsDir() || override != "" {
			return false, note, nil
		}
		override = filepath.Join(folder, child.Name())
	}
	if override == "" {
		return false, note, nil
	}
	for key, name := range matches {
		if !matchesProtocolPin(filepath.Join(override, name), pins[key]) {
			return false, note, nil
		}
	}
	return true, "Protocol Droid HD на паузе. Все четыре TGA C_DrdProt01–04 уже есть в наборе персонажей. SHA-256 совпадают.", nil
}

func matchesProtocolPin(path string, pin pinnedFile) bool {
	st, err := os.Lstat(path)
	if err != nil || linked(st) || !st.Mode().IsRegular() || st.Size() != pin.size {
		return false
	}
	f, err := localFile(path, st)
	if err != nil {
		return false
	}
	defer f.Close()
	hash := sha256.New()
	n, err := io.Copy(hash, io.LimitReader(f, pin.size+1))
	return err == nil && n == pin.size && hex.EncodeToString(hash.Sum(nil)) == pin.sha256
}
