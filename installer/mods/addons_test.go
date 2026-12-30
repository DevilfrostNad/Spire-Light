package mods

import (
	"archive/zip"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func rejected(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("unexpected success")
	}
}

func manifest(id string) string {
	return fmt.Sprintf(`[mod]
id = %q
name = 'Пример #1' # external comment
version = "1.0.0"
game = "k1"
engine_api = "0.4"
tier = 1
authors = [
    "Example", 'A "name"',
]
[capabilities]
assets = true
`, id)
}

// A generated, one-pixel uncompressed TGA, with no game assets.
var pixel = []byte{0, 0, 2, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 1, 0, 24, 0, 16, 32, 64}

func write(t *testing.T, path string, data []byte) {
	t.Helper()
	check(t, os.MkdirAll(filepath.Dir(path), 0755))
	check(t, os.WriteFile(path, data, 0644))
}
func unchanged(t *testing.T, path string, want []byte) {
	t.Helper()
	got, err := os.ReadFile(path)
	check(t, err)
	if !bytes.Equal(got, want) {
		t.Fatalf("changed file %s", path)
	}
}
func folder(t *testing.T, id string) string {
	t.Helper()
	dir := t.TempDir()
	write(t, filepath.Join(dir, "mod.toml"), []byte(manifest(id)))
	write(t, filepath.Join(dir, "Override", "demo.tga"), pixel)
	return dir
}
func archive(t *testing.T, files map[string]string) string {
	t.Helper()
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	for name, text := range files {
		hdr := &zip.FileHeader{Name: name, Method: zip.Deflate}
		if text == "<link>" {
			hdr.SetMode(os.ModeSymlink | 0777)
		}
		w, err := writer.CreateHeader(hdr)
		check(t, err)
		_, err = w.Write([]byte(text))
		check(t, err)
	}
	check(t, writer.Close())
	file := filepath.Join(t.TempDir(), "mod.ZIP")
	write(t, file, buf.Bytes())
	return file
}

func TestLifecycle(t *testing.T) {
	root := t.TempDir()
	base := filepath.Join(root, "User", "profiles", "spire-light.toml")
	write(t, base, []byte("managed"))
	rows, err := List(root)
	check(t, err)
	if len(rows) != 0 {
		t.Fatal(rows)
	}
	dir := filepath.Join(root, "User", "Addons")
	if _, err = os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("listing modified installation")
	}
	src := folder(t, "First")
	first, err := Import(root, src)
	check(t, err)
	if first != (Entry{"first", "Пример #1", "1.0.0", true}) {
		t.Fatal(first)
	}
	_, err = Import(root, src)
	rejected(t, err)
	zipfile := archive(t, map[string]string{
		"Набор/Mod.toml":          manifest("second"),
		"Набор/Override/demo.tga": string(pixel),
		"Набор/README.md":         "sample",
	})
	second, err := Import(root, zipfile)
	check(t, err)
	unchanged(t, filepath.Join(dir, "second", "mod.toml"), []byte(manifest("second")))
	rows, err = List(root)
	check(t, err)
	if len(rows) != 2 || rows[0] != first || rows[1] != second {
		t.Fatal(rows)
	}
	layer := func(id string) string {
		return fmt.Sprintf("\n[[layers]]\nkind = \"mod_folder\"\nname = %q\npath = \"../Addons/%s\"\nenabled = true\n", id, id)
	}
	want := func(expected string) {
		t.Helper()
		text, err := Layers(root)
		check(t, err)
		if text != expected {
			t.Fatalf("unexpected layers %q", text)
		}
	}
	a, b := layer(first.ID), layer(second.ID)
	want(a + b)
	rejected(t, Move(root, "first", -1))
	rejected(t, Move(root, "first", 2))
	rejected(t, Move(root, "second", 1))
	check(t, Move(root, "first", 1))
	want(b + a)
	check(t, SetEnabled(root, first.ID, false))
	want(b)
	rows, err = List(root)
	check(t, err)
	if len(rows) != 2 || rows[1].Enabled || rows[0] != second {
		t.Fatal(rows)
	}
	check(t, SetEnabled(root, first.ID, true))
	want(b + a)
	check(t, Remove(root, first.ID))
	want(b)
	rejected(t, Remove(root, "first"))
	rejected(t, SetEnabled(root, "../profiles", false))
	check(t, Remove(root, "second"))
	want("")
	unchanged(t, base, []byte("managed"))
	unchanged(t, filepath.Join(src, "Override", "demo.tga"), pixel)
	entries, err := os.ReadDir(dir)
	check(t, err)
	if len(entries) != 1 || entries[0].Name() != indexName {
		t.Fatal(entries)
	}
}

func TestRejectInvalidManifest(t *testing.T) {
	for _, id := range []string{"", "..", "../x", "a/b", "a:b", "a-", "con", "COM1.test", "aux", "-a", "NUL", "spire-light", "spire-light-characters", "override", "install", "workshop", "\nx", strings.Repeat("x", 65)} {
		_, err := metadata([]byte(manifest(id)))
		if err == nil {
			t.Errorf("accepted id %q", id)
		}
	}
	in := manifest("abc")
	for _, bad := range []string{
		"", "[mod]\nid='x'", in + "\n[wasm]\n", in + "\n[mod]", in + "\nassets=true", in + "\nwasm=true", in + "\nscripts=true", in + "\nview_wasm=true",
		strings.Replace(in, "k1", "tsl", 1), strings.Replace(in, "tier = 1", "tier = 3", 1), strings.Replace(in, "0.4", "0.5", 1),
		strings.Replace(in, "0.4", "0.3", 1) + "\nareas=true", strings.Replace(in, "1.0.0", "", 1), strings.Replace(in, "[mod]", "[mod", 1),
		strings.Replace(in, "1.0.0", `\x30`, 1), strings.Replace(in, "Пример", "\n", 1), strings.Replace(in, "authors", "commands", 1),
		in + "\n[requires]\nmods = ['bad' 'array']", in + "\n[order]\nafter=['missing bracket'", in + "\xff",
	} {
		_, err := metadata([]byte(bad))
		if err == nil {
			t.Errorf("accepted invalid manifest %q", bad)
		}
	}
	good := in + "\n[requires]\nmods=['first']\ngames = ['k1', 'tsl']\n[order]\noptional_after = ['third']\n"
	_, err := metadata([]byte("\ufeff" + strings.ReplaceAll(good, "\n", "\r\n")))
	check(t, err)
}

func TestRefuseUntrustedZIP(t *testing.T) {
	root := t.TempDir()
	for _, bad := range []string{
		"../evil.tga", `..\evil.tga`, "/Override/x.tga", "C:/Override/x.tga", "Override/aux.tga", "Override/dir./x.tga",
		"Override/link.tga", "Override/x.tga:Zone.Identifier", "Override/x.tga ", "Override/foo.ncs", "Override/bar.nss",
		"Override/DEMO.TGA", "override/other.tga", "second/mod.toml", "tools/install.exe", "file.cmd", "scripts/a.wasm", "module.mod", "Override/x.dll",
	} {
		data := "x"
		if bad == "Override/link.tga" {
			data = "<link>"
		}
		_, err := Import(root, archive(t, map[string]string{"mod.toml": manifest("abc"), "Override/demo.tga": string(pixel), bad: data}))
		if err == nil {
			t.Fatalf("accepted unsafe name %q", bad)
		}
	}
	for _, bad := range []map[string]string{
		{"mod.toml": manifest("abc"), "README.md": "ok"},
		{"Override/demo.tga": string(pixel)},
		{"pack/mod.toml": manifest("abc"), "Override/demo.tga": string(pixel)},
		{"mod.toml": manifest("abc") + strings.Repeat(" ", maxManifest), "Override/demo.tga": string(pixel)},
	} {
		_, err := Import(root, archive(t, bad))
		rejected(t, err)
	}
	entries, err := os.ReadDir(filepath.Join(root, "User", "Addons"))
	check(t, err)
	if len(entries) != 0 {
		t.Fatal(entries)
	}
}

func TestProtectOtherFiles(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "User", "Addons", "abc")
	foreign := filepath.Join(dir, "personal.txt")
	write(t, foreign, []byte("mine"))
	_, err := Import(root, folder(t, "abc"))
	rejected(t, err)
	rejected(t, Remove(root, "abc"))
	unchanged(t, foreign, []byte("mine"))
	index := filepath.Join(filepath.Dir(dir), indexName)
	for _, raw := range []string{
		"malformed", `{"Schema": 2}`, `{"Schema":1,"Unknown":1}`,
		fmt.Sprintf(`{"Schema":1,"Items":[{"ID":"../abc","Name":"x","Version":"1","Digest":"%s","Enabled":true}]}`, strings.Repeat("a", 64)),
	} {
		write(t, index, []byte(raw))
		_, err := List(root)
		rejected(t, err)
		_, err = Layers(root)
		rejected(t, err)
		_, err = Import(root, folder(t, "def"))
		rejected(t, err)
		rejected(t, Remove(root, "../abc"))
		unchanged(t, index, []byte(raw))
		unchanged(t, foreign, []byte("mine"))
	}
}

func TestChangedAfterInstall(t *testing.T) {
	for _, change := range []string{"edit", "missing", "extra", "folder", "gone"} {
		t.Run(change, func(t *testing.T) {
			root := t.TempDir()
			_, err := Import(root, folder(t, "abc"))
			check(t, err)
			dir := filepath.Join(root, "User", "Addons", "abc")
			file := filepath.Join(dir, "Override", "demo.tga")
			switch change {
			case "edit":
				write(t, file, bytes.Repeat([]byte{1}, len(pixel)))
			case "missing":
				check(t, os.Remove(file))
			case "extra":
				write(t, filepath.Join(dir, "notes.md"), []byte("user"))
			case "folder":
				check(t, os.Mkdir(filepath.Join(dir, "user"), 0755))
			case "gone":
				check(t, os.RemoveAll(dir))
			}
			_, err = Layers(root)
			rejected(t, err)
			check(t, SetEnabled(root, "abc", false))
			text, err := Layers(root)
			check(t, err)
			if text != "" {
				t.Fatal(text)
			}
			rejected(t, SetEnabled(root, "abc", true))
			if change == "gone" {
				check(t, Remove(root, "abc"))
				return
			}
			rejected(t, Remove(root, "abc"))
			if _, err = os.Stat(dir); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestRejectLinks(t *testing.T) {
	root, src := t.TempDir(), folder(t, "abc")
	linkedFile := filepath.Join(src, "Override", "other.tga")
	if err := os.Symlink(filepath.Join(src, "Override", "demo.tga"), linkedFile); err != nil {
		t.Skip(err)
	}
	_, err := Import(root, src)
	rejected(t, err)
	check(t, os.Remove(linkedFile))
	ext := t.TempDir()
	check(t, os.Symlink(src, filepath.Join(ext, "mod")))
	_, err = Import(root, filepath.Join(ext, "mod"))
	rejected(t, err)
	for _, p := range []string{"User", "User/Addons"} {
		target := filepath.Join(t.TempDir(), p)
		check(t, os.MkdirAll(filepath.Dir(target), 0755))
		check(t, os.Symlink(ext, target))
		base := filepath.Dir(target)
		if strings.Contains(p, "/") {
			base = filepath.Dir(base)
		}
		_, err = Import(base, src)
		rejected(t, err)
	}
}

func TestLimits(t *testing.T) {
	for _, name := range []string{"x/.", strings.Repeat("x", 256), strings.Repeat("x/", 16) + "a.tga", "x//file", "override/file\t.tga"} {
		if safeName(name) {
			t.Errorf("unsafe path %q", name)
		}
	}
	for _, name := range []string{"ui/tokens.json", "ui/dialog.toml", "looks/test.toml", "lighting/kinds.toml", "textures/x.png", "models/x.kjkmdl.toml", "records/x.rec.toml", "override/demo.mdl", "override/demo.mdx"} {
		if !allowed(name) {
			t.Errorf("expected support for %s", name)
		}
	}
}
