package mods

import (
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func oldPlayerHead(t *testing.T, root, id string) (string, installed) {
	t.Helper()
	if id == CarthHairID {
		legacy := strings.Replace(carthHairManifest, "0.2.0", "0.1.0", 1)
		_, err := importLocalPack(root, []byte(legacy), "Override", "p_carthh01_slp.tga", carthHairMask())
		check(t, err)
		dir, c, n, err := lookup(root, id)
		check(t, err)
		return dir, c.Items[n]
	}
	// Restore the original flat iris texels in locally generated maps.
	var manifest string
	var mask, normals []byte
	var x, y, radius float64
	switch id {
	case PFHA01ID:
		mask, normals = PFHA01Maps()
		manifest, x, y, radius = pfha01Manifest, 144.8, 135.45, 10
	case PMHB05ID:
		mask, normals = PMHB05Maps()
		manifest, x, y, radius = pmhb05Manifest, 86.35, 3.55, 19
	case PFHC01ID:
		mask, normals = PFHC01Maps()
		manifest, x, y, radius = pfhc01Manifest, 160.875, 22.5, 12
	default:
		t.Fatal(id)
	}
	for row := range 512 {
		for col := range 512 {
			if math.Hypot((float64(col)+.5)/2-x, (float64(row)+.5)/2-y) < radius {
				i := 18 + 3*(512*row+col)
				copy(normals[i:i+3], []byte{255, 128, 128})
			}
		}
	}
	_, err := addHeadMaps(root, strings.TrimPrefix(id, "sl-"), strings.Replace(manifest, "0.2.0", "0.1.0", 1), mask, normals)
	check(t, err)
	dir, c, n, err := lookup(root, id)
	check(t, err)
	return dir, c.Items[n]
}

func TestUpdatePlayerHead(t *testing.T) {
	ctx := context.Background()
	for _, id := range []string{PFHA01ID, PMHB05ID, PFHC01ID, CarthHairID} {
		t.Run(id, func(t *testing.T) {
			root := t.TempDir()
			_, err := Import(root, folder(t, "before"))
			check(t, err)
			dir, old := oldPlayerHead(t, root, id)
			_, err = Import(root, folder(t, "after"))
			check(t, err)
			check(t, EditProfile(ctx, root, 1, ProfileInfo{}, true))
			p, original, err := readProfile(dir, 1)
			check(t, err)
			// A slot referencing a different edition must remain byte-identical.
			p.Enabled[1].Digest = strings.Repeat("0", 64)
			check(t, writeList(dir, profileName(2), p))
			stale := filepath.Join(dir, profileName(2))
			raw, err := os.ReadFile(stale)
			check(t, err)
			check(t, SetEnabled(root, id, id == PMHB05ID))
			check(t, SetEnabled(root, "before", false))
			before, err := load(dir)
			check(t, err)
			got, err := UpdatePlayerHead(root, id)
			check(t, err)
			after, err := load(dir)
			check(t, err)
			want := before.Items[1].Entry
			want.Version = "0.2.0"
			if got != want || after.Items[1].Entry != want || after.Items[1].Digest == old.Digest {
				t.Fatal(got, after)
			}
			check(t, verify(dir, after.Items[1]))
			if id == CarthHairID {
				override := filepath.Join(dir, id, "Override")
				unchanged(t, filepath.Join(override, "p_carthh01_slp.tga"), carthHairMask())
				files, err := os.ReadDir(override)
				check(t, err)
				if len(files) != 2 || files[0].Name() != "p_carthh01_n.tga" || !files[0].Type().IsRegular() {
					t.Fatal("unexpected Carth materials", files)
				}
			}
			before.Items[1] = after.Items[1]
			if !slices.Equal(after.Items, before.Items) {
				t.Fatal("unrelated entries or order changed", after)
			}
			unchanged(t, stale, raw)
			rejected(t, EditProfile(ctx, root, 1, original, false))
			info, err := ProfileStatus(root, 1)
			check(t, err)
			check(t, EditProfile(ctx, root, 1, info, false))
			restored, err := load(dir)
			check(t, err)
			for i := range after.Items {
				after.Items[i].Enabled = true
			}
			if !slices.Equal(restored.Items, after.Items) {
				t.Fatal("saved profile did not restore the updated package", restored)
			}
			_, err = UpdatePlayerHead(root, id)
			rejected(t, err)
			_, err = UpdatePlayerHead(root, "before")
			rejected(t, err)
		})
	}
}

func TestUpdatePlayerHeadPinnedFiles(t *testing.T) {
	files := []string{"mod.toml"}
	for _, stage := range []string{"", "d1", "d2", "d3", "d"} {
		for _, suffix := range []string{"_n.tga", "_slp.tga"} {
			files = append(files, "Override/pmhb05"+stage+suffix)
		}
	}
	checkOriginalHeadFiles(t, PMHB05ID, files)
	checkOriginalHeadFiles(t, CarthHairID, []string{"mod.toml", "Override/p_carthh01_slp.tga"})
}

func checkOriginalHeadFiles(t *testing.T, id string, files []string) {
	t.Helper()
	dir, old := oldPlayerHead(t, t.TempDir(), id)
	path := filepath.Join(dir, old.ID)
	for _, name := range files {
		file := filepath.Join(path, name)
		body, err := os.ReadFile(file)
		check(t, err)
		altered := slices.Clone(body)
		if name == "mod.toml" {
			altered[len(altered)-1] = ' '
		} else {
			altered[len(altered)-1] ^= 1
		}
		write(t, file, altered)
		// Even a user import with matching display metadata and a valid
		// library digest must fail the independent 0.1.0 release pins.
		changed, err := pack(path, "")
		check(t, err)
		if changed.Entry != old.Entry || changed.Digest == old.Digest {
			t.Fatal("bad fixture", name)
		}
		rejected(t, originalHeads[old.ID].verifyOriginal(dir, changed))
		unchanged(t, file, altered)
		write(t, file, body)
	}
	check(t, originalHeads[old.ID].verifyOriginal(dir, old))
}

func TestUpdatePlayerHeadCarthForeignNormal(t *testing.T) {
	root := t.TempDir()
	dir, old := oldPlayerHead(t, root, CarthHairID)
	path := filepath.Join(dir, old.ID)
	normal := filepath.Join(path, "Override", "p_carthh01_n.tga")
	write(t, normal, pixel)
	// A repack with a fresh catalog digest still isn't the original 0.1.0.
	current, err := pack(path, "")
	check(t, err)
	check(t, (catalog{Schema: 1, Items: []installed{current}}).save(dir))
	_, err = UpdatePlayerHead(root, old.ID)
	rejected(t, err)
	unchanged(t, normal, pixel)
	check(t, verify(dir, current))
}

func TestUpdatePlayerHeadCarthNexus(t *testing.T) {
	ctx, root := context.Background(), t.TempDir()
	dir, old := oldPlayerHead(t, root, CarthHairID)
	check(t, EditProfile(ctx, root, 1, ProfileInfo{}, true))
	// A synthetic local pack exercises the library's Nexus ID and TPC/TGA
	// conflict rules without relying on a particular upstream archive.
	nx, err := Import(root, archive(t, map[string]string{
		"mod.toml":                  manifest(nexusPicks[0].ID()),
		"Override/P_CarthH01_N.TPC": string(nexusTestTPC()),
	}))
	check(t, err)
	check(t, EditProfile(ctx, root, 2, ProfileInfo{}, true))
	rejectConflict := func(inProfile bool) {
		t.Helper()
		snapshot := map[string][]byte{}
		for _, name := range []string{indexName, profileName(1), profileName(2)} {
			path := filepath.Join(dir, name)
			body, err := os.ReadFile(path)
			check(t, err)
			snapshot[path] = body
		}
		entry, err := UpdatePlayerHead(root, old.ID)
		if err == nil || entry != (Entry{}) || !strings.Contains(err.Error(), nx.Name) ||
			strings.Contains(err.Error(), "№ 2") != inProfile {
			t.Fatalf("expected Nexus conflict (saved=%t), got %v, %v", inProfile, entry, err)
		}
		for path, body := range snapshot {
			unchanged(t, path, body)
		}
		check(t, verify(dir, old))
	}
	rejectConflict(false)
	check(t, SetEnabled(root, nx.ID, false))
	check(t, SetEnabled(root, old.ID, false))
	rejectConflict(true)

	// A different edition in the same slot is not being migrated.
	p, _, err := readProfile(dir, 2)
	check(t, err)
	p.Enabled[0].Digest = strings.Repeat("0", 64)
	check(t, writeList(dir, profileName(2), p))
	stale, err := ProfileStatus(root, 2)
	check(t, err)
	updated, err := UpdatePlayerHead(root, old.ID)
	check(t, err)
	now, err := ProfileStatus(root, 2)
	check(t, err)
	if updated.Enabled || now != stale {
		t.Fatal("changed disabled state or migrated an unrelated profile")
	}
	info, err := ProfileStatus(root, 1)
	check(t, err)
	check(t, EditProfile(ctx, root, 1, info, false))
	rejected(t, SetEnabled(root, nx.ID, true))
}

func TestUpdatePlayerHeadRefusesUnsafeCopy(t *testing.T) {
	faults := []string{"extra", "folder", "hardlink", "symlink", "profile", "digest"}
	if runtime.GOOS == "windows" {
		faults = append(faults, "busy")
	}
	for _, fault := range faults {
		t.Run(fault, func(t *testing.T) {
			root := t.TempDir()
			dir, old := oldPlayerHead(t, root, PFHC01ID)
			target := filepath.Join(dir, old.ID)
			file := filepath.Join(target, "Override", "pfhc01d3_n.tga")
			original, err := os.ReadFile(file)
			check(t, err)
			switch fault {
			case "extra":
				write(t, filepath.Join(target, "readme.txt"), []byte("mine"))
			case "folder":
				check(t, os.Mkdir(filepath.Join(target, "Override", "keep"), 0700))
			case "hardlink":
				check(t, os.Link(file, filepath.Join(root, "external.tga")))
			case "symlink":
				real := filepath.Join(root, "outside")
				check(t, os.Rename(filepath.Dir(file), real))
				if err := os.Symlink(real, filepath.Dir(file)); err != nil {
					t.Skipf("symlinks unavailable: %v", err)
				}
			case "profile":
				check(t, os.Mkdir(filepath.Join(dir, profileName(2)), 0700))
			case "busy":
				f, err := os.Open(file)
				check(t, err)
				defer f.Close()
			case "digest":
				c, err := load(dir)
				check(t, err)
				c.Items[0].Digest = strings.Repeat("0", 64)
				check(t, c.save(dir))
			}
			index := filepath.Join(dir, indexName)
			before, err := os.ReadFile(index)
			check(t, err)
			got, err := UpdatePlayerHead(root, old.ID)
			if err == nil || got != (Entry{}) {
				t.Fatal("updated unsafe copy", got)
			}
			unchanged(t, index, before)
			unchanged(t, file, original)
		})
	}
}

func TestUpdatePlayerHeadRollback(t *testing.T) {
	for _, fault := range []string{"profile", "index"} {
		t.Run(fault, func(t *testing.T) {
			dir := t.TempDir()
			stage := filepath.Join(dir, "stage")
			names := []string{PFHA01ID, profileName(1), profileName(3)}
			paths := []string{filepath.Join(PFHA01ID, "mod.toml"), profileName(1), profileName(3)}
			for i, path := range paths {
				write(t, filepath.Join(dir, path), []byte("old"))
				if i != 2 || fault != "profile" {
					write(t, filepath.Join(stage, path), []byte("new"))
				}
			}
			blocked := errors.New("index busy")
			err := publishHead(dir, stage, names, func() error { return blocked })
			if err == nil || errors.Is(err, blocked) != (fault == "index") {
				t.Fatal("wrong failure", err)
			}
			for _, path := range paths {
				unchanged(t, filepath.Join(dir, path), []byte("old"))
			}
		})
	}
}
