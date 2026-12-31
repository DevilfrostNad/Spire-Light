package mods

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const sampleCells = "[[records]]\nrecord = 'k1:2da/objects/crate'\n[records.fields]\nlocked = 'effect #1' # ok\n" +
	"[[records]]\nrecord = \"k1:2da/objects/locker\"\n[records.fields]\nclosed = \"effect2\"\n"
const singleCell = "record='k1:2da/OBJECTS/Crate'\n[fields]\nLOCKED = 'effect3'\n"

func TestRecordCellNames(t *testing.T) {
	got, ok := recordCells([]byte("\ufeff" + strings.ReplaceAll(sampleCells, "\n", "\r\n")))
	if !ok || !slices.Equal(got, []cell{{"objects", "crate", "locked"}, {"objects", "locker", "closed"}}) {
		t.Fatal(got, ok)
	}
	got, ok = recordCells([]byte("deleted = false\n" + singleCell + "cost=-1\nvisible=true\n"))
	if !ok || !slices.Equal(got, []cell{{"objects", "crate", "locked"}, {"objects", "crate", "cost"}, {"objects", "crate", "visible"}}) {
		t.Fatal(got, ok)
	}
	for _, bad := range []string{"", "\xff", singleCell + "locked=1", singleCell + "value=\"\"\"\n[[records]]\n\"\"\"",
		singleCell + "[fields]\nkey=2", singleCell + "name='bad' junk", singleCell + sampleCells,
		sampleCells + "[[records]]", sampleCells + "key = {clear=true}", "deleted=true\n" + singleCell,
		"record='k1:2da/x/y'\n[fields]", strings.Replace(singleCell, "k1:2da", "k1:override", 1),
		strings.Replace(singleCell, "OBJECTS", "../bad", 1), strings.Replace(singleCell, "Crate", "a b", 1),
		strings.Replace(singleCell, "[fields]", "[records.fields]", 1)} {
		if keys, ok := recordCells([]byte(bad)); ok || len(keys) != 0 {
			t.Errorf("partial result for %q: %v", bad, keys)
		}
	}
}

func TestOverlapRecordPacks(t *testing.T) {
	root := t.TempDir()
	report := func(want ...string) {
		t.Helper()
		got, err := OverlapReport(context.Background(), root, true, nil)
		check(t, err)
		for _, s := range want {
			if !strings.Contains(got, s) {
				t.Fatalf("missing %q in %s", s, got)
			}
		}
		if strings.Contains(got, "неполная") {
			t.Fatal(got)
		}
	}
	add := func(id, body string) {
		t.Helper()
		src := archive(t, map[string]string{"mod.toml": strings.Replace(manifest(id), "assets", "records", 1), "records/patch.rec.toml": body})
		_, err := Import(root, src)
		check(t, err)
	}
	add("alpha", sampleCells+sampleCells)
	report("Override — 0.", "records — 2. Общих — 0.")
	add("beta", singleCell+"unlocked='effect4'")
	add("third", singleCell)
	report("records — 3. Общих — 1.", "objects / crate / locked · alpha → beta")
	check(t, Move(root, "beta", -1))
	report("beta → alpha")
	check(t, SetEnabled(root, "alpha", false))
	report("records — 2. Общих — 1.", "beta → third")
	check(t, SetEnabled(root, "third", false))
	report("records — 2. Общих — 0.")
}

func TestOverlapWholeTableAndFields(t *testing.T) {
	root := t.TempDir()
	raw := Pack{"raw", "raw"}
	both := Pack{"both", "both"}
	edit := Pack{"edit", "edit"}
	for _, p := range []Pack{both, raw} {
		write(t, filepath.Join(root, p.Path, "Override", "OBJECTS.2DA"), []byte("names only"))
	}
	for _, p := range []Pack{both, edit} {
		write(t, filepath.Join(root, p.Path, "records", "a.rec.toml"), []byte(sampleCells))
	}
	for _, ps := range [][]Pack{{both}, {raw, edit}, {edit, raw}, {both, edit}, {both, raw}, {raw, both, edit}} {
		got, err := OverlapReport(context.Background(), root, true, ps)
		check(t, err)
		if len(ps) == 1 {
			if strings.Contains(got, "→") || !strings.Contains(got, "по ячейкам — 0.") {
				t.Fatal(got)
			}
		} else if strings.Count(got, "objects.2da (Override и records)") != 1 || !strings.Contains(got, "(Override и records) · "+ps[0].ID+" → "+ps[1].ID) || !strings.Contains(got, "по ячейкам — 1.") {
			t.Fatal(got)
		}
	}
}

func TestRecordScanIncompleteAndCancelled(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "test", "records")
	write(t, filepath.Join(dir, "a.rec.toml"), []byte(singleCell))
	write(t, filepath.Join(dir, "b.rec.toml"), []byte(sampleCells+"unknown=[]"))
	write(t, filepath.Join(dir, "large.rec.toml"), make([]byte, maxRecordSize+1))
	write(t, filepath.Join(dir, "nested", "d.rec.toml"), []byte(sampleCells))
	got, err := OverlapReport(context.Background(), root, true, []Pack{{"test", "test"}})
	check(t, err)
	if !strings.Contains(got, "Первый пакет с пропусками — test.") || !strings.Contains(got, "Проверка неполная.") || !strings.Contains(got, "папок в records — 3.") || !strings.Contains(got, "records — 1. Общих — 0.") {
		t.Fatal(got)
	}
	for _, scan := range []recordScan{{bytes: recordBudget}, {cells: maxRecordCells}, {files: maxFiles}} {
		check(t, scan.read(context.Background(), filepath.Dir(dir), func(cell) { t.Fatal("exceeded limit") }))
		if scan.skipped != 4 {
			t.Fatal(scan)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var scan recordScan
	if err := scan.read(ctx, filepath.Dir(dir), func(cell) { cancel() }); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestRecordScanRefusesLinks(t *testing.T) {
	for _, folder := range []bool{false, true} {
		root := t.TempDir()
		src := filepath.Join(root, "other")
		dst := filepath.Join(root, "addon", "records")
		write(t, filepath.Join(src, "x.rec.toml"), []byte(singleCell))
		if !folder {
			src = filepath.Join(src, "x.rec.toml")
			dst = filepath.Join(dst, "x.rec.toml")
		}
		check(t, os.MkdirAll(filepath.Dir(dst), 0755))
		if err := os.Symlink(src, dst); err != nil {
			t.Skip(err)
		}
		if got, err := OverlapReport(context.Background(), root, true, []Pack{{"addon", "addon"}}); err == nil || got != "" {
			t.Fatal(err, got)
		}
	}
}
