package mods

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Tiny artificial headers only. pixel, archive and other test helpers live
// in addons_test.go. No game files or downloaded mod archives are needed.
func nexusTestTPC() []byte {
	b := make([]byte, 132)
	b[8], b[10], b[12], b[13] = 1, 1, 4, 1
	return b
}

func nexusTestSky() map[string]string {
	mdl := make([]byte, 320)
	binary.LittleEndian.PutUint32(mdl[4:], 308)
	binary.LittleEndian.PutUint32(mdl[8:], 4)
	binary.LittleEndian.PutUint32(mdl[12:], 4273776)
	binary.LittleEndian.PutUint32(mdl[52:], 196)
	return map[string]string{
		"HQ/Override/LTS_bsky01.tpc":  string(nexusTestTPC()),
		"HQ/Override/LDA_sky0001.TGA": string(pixel),
		"HQ/Override/LDA_sky0001.txi": "mipmap 1",
		"HQ/Override/M02ab_02j.mdl":   string(mdl),
		"HQ/Override/m02ab_02j.MDX":   "data",
	}
}

func verifyNexusImport(t *testing.T, root string, number int, entry Entry, want map[string]string) {
	t.Helper()
	id := fmt.Sprintf("nexus-k1-%d", number)
	if entry.ID != id || entry.Name == "" || entry.Version == "" || !entry.Enabled {
		t.Fatalf("unexpected import entry %+v", entry)
	}
	items, err := List(root)
	check(t, err)
	if len(items) != 1 || items[0] != entry {
		t.Fatalf("unexpected library %+v", items)
	}
	layer, err := Layers(root)
	check(t, err)
	if strings.Count(layer, "[[layers]]") != 1 || !strings.Contains(layer, `path = "../Addons/`+id+`"`) || !strings.Contains(layer, `kind = "mod_folder"`) {
		t.Fatalf("wrong layer %q", layer)
	}
	dir := filepath.Join(root, "User", "Addons", id, "Override")
	files, err := os.ReadDir(dir)
	check(t, err)
	if len(files) != len(want) {
		t.Fatalf("unexpected Override %v", files)
	}
	for _, f := range files {
		data, ok := want[f.Name()]
		if !ok || f.IsDir() {
			t.Fatalf("unexpected resource %q", f.Name())
		}
		unchanged(t, filepath.Join(dir, f.Name()), []byte(data))
	}
}

func TestNexusTruncatedStars(t *testing.T) {
	root, source := t.TempDir(), t.TempDir()
	data := make([]byte, 132)
	data[0], data[2], data[12], data[14], data[16] = 110, 10, 2, 1, 24
	data[128] = 0x80 // one pixel, missing the second packet
	input := filepath.Join(source, "LSP_stars02.tga")
	write(t, input, data)
	_, err := ImportNexus(context.Background(), root, source, 41, nil)
	if err == nil || !strings.Contains(err.Error(), "TGA в lsp_stars02.tga") {
		t.Fatal(err)
	}
	unchanged(t, input, data)
	entries, err := List(root)
	check(t, err)
	if len(entries) != 0 {
		t.Fatal(entries)
	}
}

func TestNexusStarsFromFolder(t *testing.T) {
	root, source := t.TempDir(), t.TempDir()
	input := filepath.Join(source, "LSP_stars02.tga")
	write(t, input, pixel)
	write(t, filepath.Join(source, "Readme.txt"), []byte("description"))
	write(t, filepath.Join(source, "Preview.png"), []byte("illustration"))
	var reports int
	e, err := ImportNexus(context.Background(), root, source, 41, func(n int, _ string) {
		reports++
		if n < 0 || n > 100 {
			t.Errorf("progress outside 0..100: %d", n)
		}
	})
	check(t, err)
	if reports == 0 {
		t.Error("no progress reported")
	}
	verifyNexusImport(t, root, 41, e, map[string]string{"lsp_stars02.tga": string(pixel)})
	check(t, SetEnabled(root, e.ID, false))
	layer, err := Layers(root)
	check(t, err)
	if layer != "" {
		t.Fatalf("disabled mod still active: %q", layer)
	}
	check(t, Remove(root, e.ID))
	unchanged(t, input, pixel)
	unchanged(t, filepath.Join(source, "Readme.txt"), []byte("description"))
}

func TestNexusSkyboxesZIP(t *testing.T) {
	root := t.TempDir()
	data := nexusTestSky()
	src := archive(t, data)
	original, err := os.ReadFile(src)
	check(t, err)
	e, err := ImportNexus(context.Background(), root, src, 69, nil)
	check(t, err)
	want := map[string]string{}
	for k, v := range data {
		want[strings.ToLower(filepath.Base(k))] = v
	}
	verifyNexusImport(t, root, 69, e, want)
	unchanged(t, src, original)
}

func TestNexusPlanetTextures(t *testing.T) {
	for _, tc := range []struct {
		id   int
		file string
	}{
		{1360, "LTS_unflr06.tpc"}, {1368, "LDA_grass07.tpc"}, {1364, "LTA_flr01a.tpc"},
		{1366, "LMA_floor03.tpc"}, {1367, "LKO_flr01.tpc"},
	} {
		t.Run(tc.file, func(t *testing.T) {
			root := t.TempDir()
			tex := string(nexusTestTPC())
			src := archive(t, map[string]string{"Override/" + tc.file: tex})
			e, err := ImportNexus(context.Background(), root, src, tc.id, nil)
			check(t, err)
			verifyNexusImport(t, root, tc.id, e, map[string]string{strings.ToLower(tc.file): tex})
		})
	}
}

// A rejected archive must not leave a partially installed add-on or
// damage unrelated files, even if a valid texture appeared before the error.
func noNexusImport(t *testing.T, number int, data map[string]string) {
	t.Helper()
	root := t.TempDir()
	sentinel := filepath.Join(root, "User", "profiles", "spire-light.toml")
	write(t, sentinel, []byte("original"))
	src := archive(t, data)
	_, err := ImportNexus(context.Background(), root, src, number, nil)
	rejected(t, err)
	unchanged(t, sentinel, []byte("original"))
	rows, err := List(root)
	check(t, err)
	if len(rows) != 0 {
		t.Fatal(rows)
	}
	dir := filepath.Join(root, "User", "Addons", fmt.Sprintf("nexus-k1-%d", number))
	if _, err := os.Lstat(dir); !os.IsNotExist(err) {
		t.Fatalf("partial import at %s: %v", dir, err)
	}
}

func TestNexusWrongPackage(t *testing.T) {
	for _, tc := range []struct {
		id   int
		file string
	}{
		{123456, "LSP_stars02.tga"}, {41, "LTS_unflr06.tga"}, {41, "Readme.txt"},
		{1360, "LDA_grass07.tga"}, {1368, "LDA_sky0001.tga"}, {1367, "LMA_floor03.tga"},
		{1364, "LKO_flr01.tga"}, {1366, "LTA_flr01a.tga"},
	} {
		t.Run(fmt.Sprintf("%d-%s", tc.id, tc.file), func(t *testing.T) {
			noNexusImport(t, tc.id, map[string]string{tc.file: string(pixel)})
		})
	}
}

func TestNexusDisallowedFiles(t *testing.T) {
	for _, tc := range []struct{ file, content string }{
		{"Setup.EXE", "MZ"}, {"extra/payload.NCS", "script"}, {"patch.BAT", "script"},
		{"LSP_nebula01.txi", "mipmap 1"}, {"lhr_planet.tga", string(pixel)},
		{"LSP_stars02.txi", "MZ"}, {"m02ab_02j.mdl", "not a texture"},
		{"LSP_nebula01.dds", "DDS "}, {"lsp_stars02.tpc", string(nexusTestTPC())},
		{"../escape.tga", string(pixel)}, {"/absolute.tga", string(pixel)},
		{"C:/test.tga", string(pixel)}, {"bad/link.tga", "<link>"},
		{"Extra/LSP_STARS02.TGA", string(pixel[:20]) + "\x10"},
	} {
		t.Run(tc.file, func(t *testing.T) {
			noNexusImport(t, 41, map[string]string{"LSP_stars02.tga": string(pixel), tc.file: tc.content})
		})
	}
}

func TestNexusBadHeaders(t *testing.T) {
	noNexusImport(t, 41, map[string]string{"LSP_stars02.tga": string(pixel[:20])})
	noNexusImport(t, 1367, map[string]string{"LKO_flr01.tpc": string(make([]byte, 132))})
	const mdl = "HQ/Override/M02ab_02j.mdl"
	const mdx = "HQ/Override/m02ab_02j.MDX"
	for name, change := range map[string]func(map[string]string){
		"one sky": func(m map[string]string) { delete(m, "HQ/Override/LTS_bsky01.tpc") },
		"same planet": func(m map[string]string) {
			delete(m, "HQ/Override/LTS_bsky01.tpc")
			m["HQ/Override/LDA_sky0002.tga"] = string(pixel)
		},
		"no model":       func(m map[string]string) { delete(m, mdl); delete(m, mdx) },
		"orphan MDX":     func(m map[string]string) { m["HQ/Override/M02ab_02l.mdx"] = "data" },
		"no MDX":         func(m map[string]string) { delete(m, mdx) },
		"mismatched MDX": func(m map[string]string) { m[mdx] = "bad" },
		"KOTOR II model": func(m map[string]string) {
			b := []byte(m[mdl])
			binary.LittleEndian.PutUint32(b[12:], 4285200)
			m[mdl] = string(b)
		},
	} {
		t.Run(name, func(t *testing.T) {
			m := nexusTestSky()
			change(m)
			noNexusImport(t, 69, m)
		})
	}
}

func TestNexusCancellation(t *testing.T) {
	for _, before := range []bool{true, false} {
		t.Run(fmt.Sprintf("before=%t", before), func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			root := t.TempDir()
			src := archive(t, nexusTestSky())
			if before {
				cancel()
			}
			_, err := ImportNexus(ctx, root, src, 69, func(n int, _ string) {
				if n > 0 {
					cancel()
				}
			})
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("expected cancellation, got %v", err)
			}
			items, err := List(root)
			check(t, err)
			if len(items) != 0 {
				t.Fatalf("cancelled package installed: %v", items)
			}
		})
	}
}
