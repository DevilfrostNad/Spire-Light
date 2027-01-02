package mods

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Only the shipped 0.1.0 manifests and maps qualify. A local import can use
// the same ID and version. Carth's original pack contained only a mask.
type headRelease struct {
	add                     func(string) (Entry, error)
	manifest, mask, normals string
}

var originalHeads = map[string]headRelease{
	PFHA01ID: {AddPFHA01,
		"2592f75a26da302f226a0b29f68ff1663b2687b2419236e879d728718a0340b2",
		"5bc3c9bfff0ca57fc3aa414bb7b9a8095a83700b6ee08f402c0cda1b1244bcbd",
		"c6555882f61dc20ce0ef8669ecbb34570ea4d352ba4466c8448013d739887304"},
	PMHB05ID: {AddPMHB05,
		"8d1d5fdc27bb15acd4d76f57dc99bd891837c94127ffb5139436c333576e059e",
		"6da725f903375dbd5f01e239c3a215e220a43899246a293be3493eca5818cef3",
		"475f0f795c13f6c910c29d9886c7aada24a209ed4914e59edde2e0c1baced069"},
	PFHC01ID: {AddPFHC01,
		"1e74e13da8ec323878ccd305aa3441fcc9de17f9ae8c8f38b70bb3fde183e449",
		"d6803811563766668eddd608e89c56130732f2d152031595a410f665956f143e",
		"05f155d8967bbbcbffaffb5729b7ba9e18acef68c0d55d09f15ba9913d63fc83"},
	CarthHairID: {AddCarthHair,
		"194f161db1d032b69be403cd4c6b1856ccd02441be9d03ced7980b6e219bee9a",
		"04022cba75573533f76f00f210463254c5f8bbe33fd4a858951ac55419f019f3", ""},
}

func privateHeadFile(path string) error {
	st, err := os.Lstat(path)
	if err != nil {
		return err
	}
	invalid := fmt.Errorf("Для обновления нужен обычный файл без ссылок. %s", path)
	if linked(st) || !st.Mode().IsRegular() {
		return invalid
	}
	f, err := openHeadFile(path)
	if err != nil {
		return err
	}
	defer f.Close()
	current, err := f.Stat()
	if err != nil {
		return err
	}
	ok, err := singleHeadLink(f)
	if err != nil {
		return err
	}
	if !ok || linked(current) || !os.SameFile(st, current) {
		return invalid
	}
	return nil
}

func (h headRelease) verifyOriginal(dir string, old installed) error {
	root := filepath.Join(dir, old.ID)
	parts, err := scan(root, nil, true, nil)
	if err != nil {
		return err
	}
	invalid := fmt.Errorf("Для обновления нужен неизменённый комплект %s версии 0.1.0.", old.ID)
	// scan normalises the spelling of mod.toml. Require the exact original
	// folder too, including the case of the manifest and Override.
	top, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	if len(top) != 2 || top[0].Name() != "Override" || top[1].Name() != "mod.toml" {
		return invalid
	}
	want := map[string]string{"mod.toml": h.manifest}
	if old.ID == CarthHairID {
		want["Override/p_carthh01_slp.tga"] = h.mask
	} else {
		for _, stage := range []string{"", "d1", "d2", "d3", "d"} {
			base := "Override/" + strings.TrimPrefix(old.ID, "sl-") + stage
			want[base+"_slp.tga"], want[base+"_n.tga"] = h.mask, h.normals
		}
	}
	assets, err := os.ReadDir(filepath.Join(root, "Override"))
	if err != nil {
		return err
	}
	if len(parts) != len(want) || len(assets) != len(want)-1 {
		return invalid
	}
	for _, file := range assets {
		if !file.Type().IsRegular() || want["Override/"+file.Name()] == "" {
			return invalid
		}
	}
	digest := sha256.New()
	var manifest bytes.Buffer
	buf := make([]byte, 128<<10)
	for _, p := range parts {
		p.pinnedSHA256 = want[p.name]
		if p.pinnedSHA256 == "" || p.size > 18+3*512*512 {
			return invalid
		}
		if err := privateHeadFile(filepath.Join(root, p.name)); err != nil {
			return err
		}
		if err := p.transfer("", digest, &manifest, buf); err != nil {
			return err
		}
	}
	entry, err := metadata(manifest.Bytes())
	entry.Enabled = old.Enabled
	if err != nil || entry != old.Entry || old.Digest != hex.EncodeToString(digest.Sum(nil)) {
		return invalid
	}
	return nil
}

// UpdatePlayerHead is an explicit action. Neither game startup nor adding
// missing stock materials automatically upgrades a user's installed copy.
func UpdatePlayerHead(root, id string) (Entry, error) {
	h, ok := originalHeads[id]
	if !ok {
		return Entry{}, errors.New("Для этого мода обновление карт головы недоступно.")
	}
	mu.Lock()
	dir, before, n, err := lookup(root, id)
	mu.Unlock()
	if err != nil {
		return Entry{}, err
	}
	old := before.Items[n]
	if old.Managed || old.Version != "0.1.0" {
		return Entry{}, errors.New("Обновить можно только исходные карты головы версии 0.1.0.")
	}
	// The stock generator takes mu itself. Prepare in a private library on
	// the same volume, then recheck the selected pack under the library lock.
	tmp, err := os.MkdirTemp(dir, ".spire-head-")
	if err != nil {
		return Entry{}, err
	}
	defer os.RemoveAll(tmp)
	generated, err := h.add(tmp)
	if err != nil {
		return Entry{}, err
	}
	mu.Lock()
	defer mu.Unlock()
	dir, c, n, err := lookup(root, id)
	if err != nil {
		return Entry{}, err
	}
	staging, ready, i, err := lookup(tmp, id)
	if err != nil {
		return Entry{}, err
	}
	next := ready.Items[i]
	if c.Items[n] != old || generated != next.Entry || next.Managed || next.Version != "0.2.0" || next.Name != old.Name {
		return Entry{}, errors.New("Состав комплекта изменился. Откройте список модов заново.")
	}
	if err := verify(staging, next); err != nil {
		return Entry{}, err
	}
	next.Enabled = old.Enabled
	if next.Enabled {
		if err := checkNexusConflicts(dir, filepath.Join(staging, id), c, id); err != nil {
			return Entry{}, err
		}
	}
	if err := h.verifyOriginal(dir, old); err != nil {
		return Entry{}, err
	}
	names := []string{id}
	for slot := 1; slot <= ProfileCount; slot++ {
		p, info, err := readProfile(dir, slot)
		if err != nil {
			return Entry{}, err
		}
		for i, saved := range p.Enabled {
			if saved.ID != id || saved.Version != old.Version || saved.Digest != old.Digest {
				continue
			}
			// Only Carth gains an additional resource. A saved slot can enable
			// both packs even if either is disabled in the live catalog.
			if id == CarthHairID {
				if err := checkNexusConflicts(dir, filepath.Join(staging, id), catalog{Items: p.Enabled}, id); err != nil {
					return Entry{}, fmt.Errorf("Профиль модов № %d. %w Проверьте и сохраните профиль заново.", slot, err)
				}
			}
			p.Enabled[i].Version, p.Enabled[i].Digest = next.Version, next.Digest
			name := profileName(slot)
			if err := privateHeadFile(filepath.Join(dir, name)); err != nil {
				return Entry{}, err
			}
			if err := writeList(staging, name, p); err != nil {
				return Entry{}, err
			}
			if _, now, err := readProfile(dir, slot); err != nil || now != info {
				return Entry{}, errors.New("Профиль модов изменился. Повторите обновление.")
			}
			names = append(names, name)
		}
	}
	if err := privateHeadFile(filepath.Join(dir, indexName)); err != nil {
		return Entry{}, err
	}
	if current, err := load(dir); err != nil || !slices.Equal(current.Items, c.Items) {
		return Entry{}, errors.New("Список модов изменился. Повторите обновление.")
	}
	c.Items[n] = next
	if err := publishHead(dir, staging, names, func() error { return c.save(dir) }); err != nil {
		return Entry{}, err
	}
	return next.Entry, nil
}

// The index is the final commit. Keep backups outside staging so a failed
// restore cannot be erased by the caller's cleanup.
func publishHead(dir, staging string, names []string, save func() error) error {
	backup, err := os.MkdirTemp(dir, ".spire-head-backup-")
	if err != nil {
		return err
	}
	defer os.Remove(backup)
	var moved []string
	rollback := func(cause error) error {
		for _, name := range slices.Backward(moved) {
			path := filepath.Join(dir, name)
			if err := os.Rename(path, filepath.Join(staging, name)); err != nil {
				cause = errors.Join(cause, err)
				continue
			}
			cause = errors.Join(cause, os.Rename(filepath.Join(backup, name), path))
		}
		return cause
	}
	for _, name := range names {
		path, saved := filepath.Join(dir, name), filepath.Join(backup, name)
		if err := os.Rename(path, saved); err != nil {
			return rollback(err)
		}
		if err := os.Rename(filepath.Join(staging, name), path); err != nil {
			return rollback(errors.Join(err, os.Rename(saved, path)))
		}
		moved = append(moved, name)
	}
	if err := save(); err != nil {
		return rollback(err)
	}
	// A later cleanup failure cannot undo the published catalog. Leave any
	// undeletable backup outside the active layers.
	_ = os.RemoveAll(backup)
	return nil
}
