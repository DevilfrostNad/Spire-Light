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
	for _, id := range []string{PFHA01ID, PMHB05ID, PFHC01ID} {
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
	root := t.TempDir()
	dir, old := oldPlayerHead(t, root, PMHB05ID)
	path := filepath.Join(dir, old.ID)
	files := []string{"mod.toml"}
	for _, stage := range []string{"", "d1", "d2", "d3", "d"} {
		for _, suffix := range []string{"_n.tga", "_slp.tga"} {
			files = append(files, "Override/pmhb05"+stage+suffix)
		}
	}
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
