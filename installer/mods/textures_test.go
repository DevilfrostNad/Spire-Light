package mods

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Exercise the entire import, including staging and revalidation, with
// synthetic content. No original textures are needed on CI.
func TestTextureFolderLifecycle(t *testing.T) {
	pin := func(b []byte) pinnedFile { return pinnedFile{int64(len(b)), fmt.Sprintf("%x", sha256.Sum256(b))} }
	orig := textureSets[0]
	t.Cleanup(func() { textureSets[0] = orig })
	note := []byte("example")
	textureSets[0] = textureSet{"example-k1", "Fixture", "1.0", "Example", "https://example.org/mod/", map[string]pinnedFile{
		"test.tga": pin(pixel), "readme.txt": pin(note),
	}}
	root, src := t.TempDir(), t.TempDir()
	file := filepath.Join(src, "TeSt.TGA")
	write(t, file, pixel)
	refuse := func() {
		t.Helper()
		_, err := Import(root, src)
		rejected(t, err)
		files, err := os.ReadDir(filepath.Join(root, "User", "Addons"))
		check(t, err)
		if len(files) != 0 {
			t.Fatalf("left behind %v", files)
		}
	}
	refuse()
	write(t, filepath.Join(src, "readme.txt"), note)
	// Flat folder recognition must not extend to ZIPs or to the
	// revalidation of installed trees missing their manifest.
	_, err := Import(root, archive(t, map[string]string{"test.tga": string(pixel), "readme.txt": string(note)}))
	rejected(t, err)
	_, err = pack(src, "")
	rejected(t, err)
	write(t, filepath.Join(src, "readme.txt"), []byte("Example"))
	refuse()
	write(t, filepath.Join(src, "readme.txt"), note)
	for _, extra := range []string{"junk.txt", "setup.exe", "nested/test.tga"} {
		path := filepath.Join(src, extra)
		write(t, path, pixel)
		refuse()
		check(t, os.Remove(path))
		if extra == "nested/test.tga" {
			refuse()
			check(t, os.Remove(filepath.Dir(path)))
		}
	}
	write(t, file, pixel[:len(pixel)-1])
	refuse()
	changed := append([]byte(nil), pixel...)
	changed[len(changed)-1] ^= 1
	write(t, file, changed)
	refuse()
	write(t, file, pixel)
	row, err := Import(root, src)
	check(t, err)
	if row != (Entry{"example-k1", "Fixture", "1.0", true}) {
		t.Fatal(row)
	}
	dst := filepath.Join(root, "User", "Addons", row.ID)
	asset := filepath.Join(dst, "Override", "test.tga")
	unchanged(t, asset, pixel)
	unchanged(t, filepath.Join(dst, "readme.txt"), note)
	write(t, filepath.Join(root, "User", "Characters", "Override", "TEST.tpc"), []byte("fixture"))
	report, err := OverlapReport(context.Background(), root, true, []Pack{{"characters", "User/Characters"}})
	check(t, err)
	if !strings.Contains(report, "Override — 1.") || !strings.Contains(report, row.ID) {
		t.Fatal(report)
	}
	if _, err = Import(root, src); err == nil {
		t.Fatal("duplicate")
	}
	layers, err := Layers(root)
	check(t, err)
	if !strings.Contains(layers, row.ID) {
		t.Fatal(layers)
	}
	write(t, asset, changed)
	_, err = Layers(root)
	rejected(t, err)
	check(t, SetEnabled(root, row.ID, false))
	layers, err = Layers(root)
	check(t, err)
	if layers != "" {
		t.Fatal(layers)
	}
	rejected(t, SetEnabled(root, row.ID, true))
	rejected(t, Remove(root, row.ID))
	write(t, asset, pixel)
	check(t, SetEnabled(root, row.ID, true))
	check(t, Remove(root, row.ID))
	unchanged(t, file, pixel)
}

func TestTextureSets(t *testing.T) {
	for _, s := range textureSets {
		var input []part
		for k, p := range s.files {
			asset := strings.HasSuffix(k, ".tga") || (s.id == quanonID && strings.HasSuffix(k, ".txi")) ||
				(s.id == quanonNormalsID && strings.HasSuffix(k, ".tpc"))
			if k != strings.ToLower(k) || len(p.sha256) != 64 || p.size <= 0 || !component(k) || (k != "readme.txt" && !asset) {
				t.Fatal(k)
			}
			input = append(input, part{name: k, size: p.size})
		}
		_, parts, err := textureInventory(input, textureSets[:])
		check(t, err)
		if len(parts) != len(input)+1 || parts[0].name != "mod.toml" {
			t.Fatal(s.id)
		}
		var b bytes.Buffer
		check(t, parts[0].transfer("", io.Discard, &b, nil))
		row, err := metadata(b.Bytes())
		check(t, err)
		if row != (Entry{s.id, s.name, s.version, true}) {
			t.Fatal(row)
		}
		input[1] = input[0]
		_, err = textureFolder(input, textureSets[:])
		rejected(t, err)
	}
}

func TestQuanonEbonHawk(t *testing.T) {
	var input []part
	var total int64
	counts := map[string]int{}
	for _, s := range textureSets {
		if s.id != "ds-k1-2073" {
			continue
		}
		if _, ok := s.files["readme.txt"]; !ok {
			t.Fatal("missing original readme")
		}
		for name, pin := range s.files {
			counts[filepath.Ext(name)]++
			total += pin.size
			input = append(input, part{name: strings.ToUpper(name), size: pin.size})
		}
		for _, screen := range []string{"leh_scre01.tga", "leh_scre02.tga", "leh_scre03.tga"} {
			if _, ok := s.files[screen]; !ok || !ReplacesHawkPanel(screen) {
				t.Fatal("missing screen conflict", screen)
			}
		}
	}
	if len(input) != 81 || counts[".tga"] != 48 || counts[".txi"] != 32 || counts[".txt"] != 1 || total != 320870906 {
		t.Fatal("unexpected inventory", counts, total)
	}
	parts, err := textureFolder(input, textureSets[:])
	check(t, err)
	var b bytes.Buffer
	check(t, parts[0].transfer("", io.Discard, &b, nil))
	row, err := metadata(b.Bytes())
	check(t, err)
	if row != (Entry{"ds-k1-2073", "Quanon's Ebon Hawk Interior", "1.0.0", true}) ||
		!strings.Contains(b.String(), `authors = ["Quanon"]`) || !strings.Contains(b.String(), "redistributable = false") {
		t.Fatal(b.String())
	}
	for i, p := range parts[1:] {
		want := strings.ToLower(input[i].name)
		if want != "readme.txt" {
			want = "Override/" + want
		}
		if p.name != want || p.pinnedSHA256 == "" {
			t.Fatal("unexpected texture destination or missing checksum", p.name)
		}
	}
}

// Supply the original flat directory, including readme.txt. Only the
// temporary installation is modified.
func TestOriginalQuanonEbonHawk(t *testing.T) {
	src := os.Getenv("SPIRE_QUANON_TEST_DIR")
	if src == "" {
		t.Skip("requires local Quanon Ebon Hawk textures")
	}
	root := t.TempDir()
	_, err := AddHawkPanels(root)
	check(t, err)
	row, err := Import(root, src)
	check(t, err)
	if row != (Entry{"ds-k1-2073", "Quanon's Ebon Hawk Interior", "1.0.0", true}) {
		t.Fatal(row)
	}
	assertLayers := func(quanon bool) {
		t.Helper()
		layers, err := Layers(root)
		check(t, err)
		if strings.Contains(layers, row.ID) != quanon || strings.Contains(layers, HawkID) == quanon {
			t.Fatalf("Quanon enabled=%v, got %s", quanon, layers)
		}
	}
	assertLayers(true)
	check(t, SetEnabled(root, row.ID, false))
	assertLayers(false)
	check(t, SetEnabled(root, row.ID, true))
	assertLayers(true)
}

func TestBrunettePFHC01(t *testing.T) {
	var input []part
	for _, stage := range []string{"", "d1", "d2", "d3", "d"} {
		if !ReplacesPFHC01("PFHC01"+stage+".tga") || ReplacesPFHC01("PO_PFHC1"+stage+".tga") {
			t.Fatalf("wrong Effix head/portrait conflict for %q", stage)
		}
		input = append(input, part{name: "PFHC01" + stage + ".tga", size: 1048620},
			part{name: "PO_PFHC1" + stage + ".tga", size: 49196})
	}
	base, parts, err := textureInventory(input, textureSets[:])
	check(t, err)
	if len(effixDarkHashes) != 4 {
		t.Fatal("expected exactly four ExtraDark replacements")
	}
	for _, name := range []string{"pfhc01d.tga", "pfhc01d3.tga", "po_pfhc1d.tga", "po_pfhc1d3.tga"} {
		if pin := effixDarkHashes[name]; len(pin) != 64 || pin == base.files[name].sha256 {
			t.Fatal("invalid ExtraDark pin", name)
		}
	}
	var b bytes.Buffer
	check(t, parts[0].transfer("", io.Discard, &b, nil))
	row, err := metadata(b.Bytes())
	check(t, err)
	if row != (Entry{"ds-k1-2697", "Brunette PFHC01", "1.0.1", true}) ||
		!strings.Contains(b.String(), `authors = ["Effix(ian)"]`) ||
		!strings.Contains(b.String(), "redistributable = false") {
		t.Fatal(b.String())
	}
	for i, p := range parts[1:] {
		if p.name != "Override/"+strings.ToLower(input[i].name) || p.pinnedSHA256 == "" {
			t.Fatal(p.name)
		}
	}
	_, err = textureFolder(input[:len(input)-1], textureSets[:])
	rejected(t, err)
	input[8].name = "ExtraDark_Variant/PFHC01d.tga"
	_, err = textureFolder(input, textureSets[:])
	rejected(t, err)
}

// Exercise the real staging and rollback path without sharing any author
// assets. The two sets have the same names and byte counts in every slot.
func TestBrunettePFHC01Variants(t *testing.T) {
	idx := -1
	for i, s := range textureSets {
		if s.id == "ds-k1-2697" {
			idx = i
		}
	}
	if idx < 0 {
		t.Fatal("missing Effix set")
	}
	base, dark := textureSets[idx], effixDarkHashes
	t.Cleanup(func() { textureSets[idx], effixDarkHashes = base, dark })
	textureSets[idx].files = map[string]pinnedFile{}
	effixDarkHashes = map[string]string{}
	root, src := t.TempDir(), t.TempDir()
	put := func(name, variant string) {
		write(t, filepath.Join(src, strings.ToUpper(name)), []byte(variant+name))
	}
	for name := range base.files {
		pin := pinnedFile{int64(len(name) + 1), fmt.Sprintf("%x", sha256.Sum256([]byte("A"+name)))}
		textureSets[idx].files[name] = pin
		if _, ok := dark[name]; ok {
			effixDarkHashes[name] = fmt.Sprintf("%x", sha256.Sum256([]byte("B"+name)))
			put(name, "B")
		}
	}
	reject := func() {
		t.Helper()
		_, err := Import(root, src)
		rejected(t, err)
		items, err := os.ReadDir(filepath.Join(root, "User", "Addons"))
		check(t, err)
		if len(items) != 0 {
			t.Fatal("partial import left files", items)
		}
	}
	reject() // Only the four files from ExtraDark_Variant.
	for name := range base.files {
		if _, ok := dark[name]; !ok {
			put(name, "A")
		}
	}
	for name := range dark {
		put(name, "A")
		reject() // One base file among three ExtraDark files, including the selector.
		put(name, "B")
	}
	put("po_pfhc1d.tga", "X")
	reject()
	put("po_pfhc1d.tga", "B")
	put("pfhc01d2.tga", "X")
	reject() // The six common files are still pinned.
	put("pfhc01d2.tga", "A")
	// Swapping even the identifying portrait after selection must fail
	// the hash check during transfer.
	selected, err := scan(src, nil, false, nil)
	check(t, err)
	found := false
	for _, p := range selected {
		if p.name == "Override/po_pfhc1d.tga" {
			found = true
			put("po_pfhc1d.tga", "A")
			if err := p.transfer("", io.Discard, nil, nil); err == nil || !strings.Contains(err.Error(), "SHA-256") {
				t.Fatal("selector was not rechecked", err)
			}
			put("po_pfhc1d.tga", "B")
		}
	}
	if !found {
		t.Fatal("missing variant selector")
	}
	item, err := Import(root, src)
	check(t, err)
	if item != (Entry{"ds-k1-2697", "Brunette PFHC01 ExtraDark", "1.0.1", true}) {
		t.Fatal(item)
	}
	for name := range dark {
		put(name, "A")
	}
	_, err = Import(root, src)
	rejected(t, err)
	check(t, SetEnabled(root, item.ID, false))
	check(t, Remove(root, item.ID))
	item, err = Import(root, src)
	check(t, err)
	if item != (Entry{"ds-k1-2697", "Brunette PFHC01", "1.0.1", true}) {
		t.Fatal(item)
	}
}

// Optional local test. Supply the two unmodified, unpacked directories
// as droid/ and beam/ below SPIRE_TEXTURE_TEST_DIR.
func TestOriginalTextureFolders(t *testing.T) {
	src := os.Getenv("SPIRE_TEXTURE_TEST_DIR")
	if src == "" {
		t.Skip("requires local author packages")
	}
	root := t.TempDir()
	dirs := []string{"droid", "beam"}
	for j, dir := range dirs {
		s := textureSets[j]
		row, err := Import(root, filepath.Join(src, dir))
		check(t, err)
		if row != (Entry{s.id, s.name, s.version, true}) {
			t.Fatal(row)
		}
	}
	report, err := OverlapReport(context.Background(), root, true, nil)
	check(t, err)
	if !strings.Contains(report, "Override — 0.") {
		t.Fatal(report)
	}
	check(t, Move(root, textureSets[1].id, -1))
	layers, err := Layers(root)
	check(t, err)
	if strings.Index(layers, textureSets[1].id) < 0 || strings.Index(layers, textureSets[1].id) >= strings.Index(layers, textureSets[0].id) {
		t.Fatal(layers)
	}
	for _, s := range textureSets[:len(dirs)] {
		check(t, SetEnabled(root, s.id, false))
		check(t, SetEnabled(root, s.id, true))
		check(t, Remove(root, s.id))
	}
	layers, err = Layers(root)
	check(t, err)
	if layers != "" {
		t.Fatal(layers)
	}
}

// Supply just the ten original TGA files in SPIRE_EFFIX_TEST_DIR.
func TestOriginalBrunettePFHC01(t *testing.T) {
	src := os.Getenv("SPIRE_EFFIX_TEST_DIR")
	if src == "" {
		t.Skip("requires local Effix(ian) base textures")
	}
	root := t.TempDir()
	addHeadFixture(t, root, PFHC01ID, "pfhc01_slp.tga")
	row, err := Import(root, src)
	check(t, err)
	if row != (Entry{"ds-k1-2697", "Brunette PFHC01", "1.0.1", true}) {
		t.Fatal(row)
	}
	write(t, filepath.Join(root, "User", "Characters", "Override", "pfhc01.tpc"), []byte("fixture"))
	report, err := OverlapReport(context.Background(), root, true, []Pack{{"characters", "User/Characters"}})
	check(t, err)
	if !strings.Contains(report, "Override — 1.") || !strings.Contains(report, row.ID) {
		t.Fatal(report)
	}
	assertLayers := func(effix bool) {
		t.Helper()
		layers, err := Layers(root)
		check(t, err)
		if strings.Contains(layers, row.ID) != effix || strings.Contains(layers, PFHC01ID) == effix {
			t.Fatalf("Effix enabled=%v, layers %s", effix, layers)
		}
	}
	assertLayers(true)
	check(t, SetEnabled(root, row.ID, false))
	assertLayers(false)
	check(t, SetEnabled(root, row.ID, true))
	assertLayers(true)
	check(t, Remove(root, row.ID))
	assertLayers(false)
}

// Supply ten TGA files after applying the four replacements as directed
// by Effix(ian). Only the temporary installation is modified.
func TestOriginalBrunettePFHC01ExtraDark(t *testing.T) {
	src := os.Getenv("SPIRE_EFFIX_DARK_TEST_DIR")
	if src == "" {
		t.Skip("requires local Effix(ian) ExtraDark textures")
	}
	root := t.TempDir()
	_, err := AddPFHC01(root)
	check(t, err)
	const id = "ds-k1-2697"
	base := os.Getenv("SPIRE_EFFIX_TEST_DIR")
	if base != "" {
		row, err := Import(root, base)
		check(t, err)
		if row != (Entry{id, "Brunette PFHC01", "1.0.1", true}) {
			t.Fatal(row)
		}
		check(t, SetEnabled(root, id, false))
		_, err = Import(root, src)
		rejected(t, err) // Disabled does not mean safe to overwrite.
		check(t, Remove(root, id))
	}
	row, err := Import(root, src)
	check(t, err)
	if row != (Entry{id, "Brunette PFHC01 ExtraDark", "1.0.1", true}) {
		t.Fatal(row)
	}
	assert := func(active bool) {
		t.Helper()
		layers, err := Layers(root)
		check(t, err)
		if strings.Contains(layers, id) != active || strings.Contains(layers, PFHC01ID) == active {
			t.Fatalf("ExtraDark enabled=%v, layers %s", active, layers)
		}
	}
	assert(true)
	check(t, SetEnabled(root, id, false))
	assert(false)
	check(t, SetEnabled(root, id, true))
	assert(true)
	check(t, Remove(root, id))
	assert(false)
	if base != "" {
		row, err := Import(root, base)
		check(t, err)
		if row.Name != "Brunette PFHC01" {
			t.Fatal(row)
		}
		assert(true)
	}
}
