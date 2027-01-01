package mods

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestQuanonNormalImport(t *testing.T) {
	src, root := t.TempDir(), t.TempDir()
	// Use the real inventory and synthetic bytes. The local-only test
	// below exercises the original pins and the paired release digest.
	var total int64
	pins := map[string]pinnedFile{}
	for file, pin := range quanonNormals.files {
		total += pin.size
		data := []byte(file)
		pins[file] = pinnedFile{int64(len(data)), fmt.Sprintf("%x", sha256.Sum256(data))}
		write(t, filepath.Join(src, strings.ToUpper(file)), data)
	}
	if len(pins) != 15 || total != 13*1398328+2*349752 {
		t.Fatal(len(pins), total)
	}
	for i, set := range textureSets {
		if set.id == quanonNormalsID {
			t.Cleanup(func() { textureSets[i] = set })
			textureSets[i].files = pins
			break
		}
	}
	for _, file := range []string{"leh_wall01b.tpc", "leh_wall03b2.tpc", "leh_floor05b.tpc"} {
		path := filepath.Join(src, strings.ToUpper(file))
		write(t, path, []byte(strings.ToUpper(file)))
		_, err := Import(root, src)
		rejected(t, err)
		write(t, path, []byte(file))
	}
	item, err := Import(root, src)
	check(t, err)
	if item != (Entry{quanonNormalsID, quanonNormals.name, "1.0.0", true}) {
		t.Fatal(item)
	}
	folder := filepath.Join(root, "User", "Addons", item.ID, "Override")
	files, err := os.ReadDir(folder)
	check(t, err)
	if len(files) != 9 {
		t.Fatal(files)
	}
	for _, stem := range []string{"blwall04", "blwall05", "brwall03", "eng01", "floor05", "grwall01", "pipewall", "wall02", "wall03"} {
		unchanged(t, filepath.Join(folder, "leh_"+stem+"_n.tpc"), []byte("leh_"+stem+"b.tpc"))
	}
	ctx := context.Background()
	check(t, EditProfile(ctx, root, 1, slot(t, root, 1), true))
	check(t, SetEnabled(root, item.ID, false))
	check(t, EditProfile(ctx, root, 1, slot(t, root, 1), false))
	for _, other := range []bool{false, true} {
		if other {
			addHeadFixture(t, root, quanonID, "leh_floor05.tga")
		}
		layers, err := Layers(root)
		check(t, err)
		report, err := OverlapReport(ctx, root, true, nil)
		check(t, err)
		list, err := List(root)
		check(t, err)
		if strings.Contains(layers, item.ID) || !strings.Contains(report, "Рельеф Quanon приостановлен") || list[0] != item {
			t.Fatal(layers, report, list)
		}
	}
	check(t, Remove(root, item.ID))
}

func TestQuanonNormalReplacements(t *testing.T) {
	root := t.TempDir()
	for _, tc := range []struct {
		name  string
		pause bool
	}{
		{"Override/LEH_floor05.TGA", true}, {"Override/LEH_grwall01_n.TXI", true},
		{"textures/leh_pipewall_N.png", true}, {"Override/leh_wall01.tpc", false},
		{"Override/leh_floor06.tga", false}, {"textures/leh_floor05.txi", false},
	} {
		_, err := Import(root, archive(t, map[string]string{"mod.toml": manifest("other"), tc.name: string(pixel)}))
		check(t, err)
		dir, c, _, err := lookup(root, "other")
		check(t, err)
		c.Items = append(c.Items, installed{Entry: Entry{ID: quanonNormalsID, Enabled: true}}, installed{Entry: Entry{ID: quanonID, Enabled: true}, Digest: quanonDigest})
		selected, note, err := c.resolveQuanon(dir, false)
		check(t, err)
		if !c.Items[1].Enabled || selected.Items[1].Enabled == tc.pause || strings.Contains(note, "other") != tc.pause {
			t.Fatal(tc.name, note)
		}
		check(t, Remove(root, "other"))
	}
}

// Optional. Both directories must be flat, unmodified author releases.
func TestOriginalQuanonNormals(t *testing.T) {
	base, extra := os.Getenv("SPIRE_QUANON_TEST_DIR"), os.Getenv("SPIRE_QUANON_NORMALS_TEST_DIR")
	if base == "" || extra == "" {
		t.Skip("requires both local Quanon releases")
	}
	root := t.TempDir()
	_, err := AddHawkPanels(root)
	check(t, err)
	_, err = Import(root, extra)
	check(t, err)
	_, err = Import(root, base)
	check(t, err)
	ctx := context.Background()
	test := func(normals, panels bool) {
		t.Helper()
		layers, err := Layers(root)
		check(t, err)
		if strings.Contains(layers, quanonNormalsID) != normals || strings.Contains(layers, HawkID) != panels || strings.Contains(layers, `name = "ds-k1-2073"`) == panels {
			t.Fatal(layers)
		}
	}
	test(true, false)
	check(t, Move(root, quanonNormalsID, 1))
	test(true, false)
	check(t, SetEnabled(root, quanonID, false))
	test(false, true)
	check(t, EditProfile(ctx, root, 1, slot(t, root, 1), true))
	check(t, SetEnabled(root, quanonID, true))
	test(true, false)
	check(t, EditProfile(ctx, root, 1, slot(t, root, 1), false))
	test(false, true)
	check(t, SetEnabled(root, quanonID, true))
	addHeadFixture(t, root, "test-wall", "LEH_wall03.tpc")
	test(false, false)
	check(t, SetEnabled(root, "test-wall", false))
	test(true, false)
	check(t, SetEnabled(root, quanonNormalsID, false))
	test(false, false)
	check(t, SetEnabled(root, quanonNormalsID, true))
	write(t, filepath.Join(root, "User", "Addons", quanonNormalsID, "Override", "leh_floor05_n.tpc"), pixel)
	_, err = Layers(root)
	rejected(t, err)
}
