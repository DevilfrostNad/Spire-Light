package main

// These tests only write to temporary directories. The synthetic player is
// never run and every installation disables desktop shortcut creation.
import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func testOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func putTest(t *testing.T, path, body string) {
	t.Helper()
	testOK(t, os.MkdirAll(filepath.Dir(path), 0700))
	testOK(t, os.WriteFile(path, []byte(body), 0600))
}

func readTest(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	testOK(t, err)
	return string(b)
}

func missingTest(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("expected no %s, got %v", path, err)
	}
}

// Include directories and the install record itself, independently of the
// inventory used by the installer. This catches partial or abandoned stages.
func snapshotTest(t *testing.T, root string) map[string]string {
	t.Helper()
	result := map[string]string{}
	testOK(t, filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if d.IsDir() {
			result[rel] = "directory"
		} else if d.Type()&os.ModeSymlink != 0 {
			result[rel], err = os.Readlink(path)
		} else {
			result[rel] = readTest(t, path)
		}
		return err
	}))
	return result
}

func unchangedTest(t *testing.T, root string, before map[string]string) {
	t.Helper()
	after := snapshotTest(t, root)
	for name, data := range before {
		if current, ok := after[name]; !ok || current != data {
			t.Errorf("%s changed or missing in %s", name, root)
		}
	}
	for name := range after {
		if _, ok := before[name]; !ok {
			t.Errorf("unexpected %s in %s", name, root)
		}
	}
}

func testZip(t *testing.T, body map[string]string) []byte {
	t.Helper()
	var data bytes.Buffer
	z := zip.NewWriter(&data)
	for name, content := range body {
		out, err := z.Create(name)
		testOK(t, err)
		_, err = out.Write([]byte(content))
		testOK(t, err)
	}
	testOK(t, z.Close())
	return data.Bytes()
}

func putZip(t *testing.T, p payload, name string, files map[string]string) {
	t.Helper()
	body := testZip(t, files)
	p.fs.(fstest.MapFS)[name] = &fstest.MapFile{Data: body}
	p.sums[name] = fmt.Sprintf("%x", sha256.Sum256(body))
}

func testPlayer(t *testing.T) map[string]string {
	exe := "synthetic player"
	doc, err := json.Marshal(map[string]string{"engine": "0.26.1", "spire": engineVersion,
		"commit": upstream, "sha256": fmt.Sprintf("%x", sha256.Sum256([]byte(exe))), "patch_sha256": patch, "portraits_sha256": portraitPatch, "detail_sha256": detailPatch})
	testOK(t, err)
	return map[string]string{"kjk.exe": exe, "SPIRE-ENGINE.json": string(doc),
		"LICENSE.txt": "notice", "NOTICE.txt": "notice", "THIRD-PARTY-LICENSES.html": "notice"}
}

func testInstaller(t *testing.T) (installer, options) {
	t.Helper()
	base := t.TempDir()
	games := filepath.Join(base, "Steam")
	o := options{K1: filepath.Join(games, "swkotor"), K2: filepath.Join(games, "swkotor2"), Preset: "balanced", Geometry: true}
	for _, dir := range []string{o.K1, o.K2} {
		for _, name := range []string{"chitin.key", "dialog.tlk", "modules/area.rim", "saves/original", "Override/user.txt", filepath.Base(dir) + ".exe"} {
			putTest(t, filepath.Join(dir, name), name)
		}
	}
	before := snapshotTest(t, games)
	t.Cleanup(func() { unchangedTest(t, games, before) })
	p := payload{fs: fstest.MapFS{}, sums: map[string]string{}}
	putZip(t, p, "engine.zip", testPlayer(t))
	for file, id := range map[string]string{"full.zip": "full", "lite.zip": "lite", "haze.zip": "dantooine-haze"} {
		putZip(t, p, file, map[string]string{"mod.toml": `[mod]` + "\n" + `id = "spire-light-` + id + `"`, "looks/fixture.toml": id})
	}
	s := installer{root: filepath.Join(base, "Моя игра"), self: filepath.Join(base, "setup.exe"),
		data: p, report: func(int, string) {}, inspect: func(root string, i installation) error {
			profile := filepath.Join(root, profilePath)
			txt := readTest(t, profile)
			if !strings.Contains(txt, `game = "k1"`) || strings.Count(txt, "[[layers]]") != len(i.layers())+3 ||
				strings.Count(txt, "enabled = false") != 2 {
				t.Fatalf("unexpected profile %s", txt)
			}
			var names []string
			for _, line := range strings.Split(txt, "\n") {
				if rel, ok := strings.CutPrefix(line, `path = "`); ok {
					layer := filepath.Join(filepath.Dir(profile), strings.TrimSuffix(rel, `"`))
					if filepath.Dir(layer) != filepath.Join(root, "App", "Mods") {
						t.Fatalf("invalid layer %s", layer)
					}
					if !strings.Contains(readTest(t, filepath.Join(layer, "mod.toml")), filepath.Base(layer)) {
						t.Fatalf("wrong layer %s", layer)
					}
					names = append(names, filepath.Base(layer))
				}
			}
			if !slices.Equal(names, i.layers()) {
				t.Fatalf("layers %v", names)
			}
			// A real profile check can initialize default settings in staging.
			putTest(t, filepath.Join(root, configPath), `{"temporary":"1"}`)
			return nil
		}}
	putTest(t, s.self, "test setup")
	return s, o
}

func installTest(t *testing.T, s installer, o options) installation {
	t.Helper()
	if o.Shortcut {
		t.Fatal("desktop interaction disabled for tests")
	}
	notice, err := s.install(o)
	testOK(t, err)
	if notice != "" {
		t.Fatal(notice)
	}
	got, err := readRecord(s.root)
	testOK(t, err)
	if got.Version != version || got.ShortcutSHA != "" || got.K1 != o.K1 || got.K2 != o.K2 || got.Preset != o.Preset {
		t.Fatalf("unexpected record %+v", got)
	}
	testOK(t, checkProfile(s.root, got))
	files, err := inventory(filepath.Join(s.root, "App"))
	testOK(t, err)
	if !reflect.DeepEqual(files, got.Files) || got.PlayerSHA != files["Engine/kjk.exe"] {
		t.Fatal("bad inventory")
	}
	return got
}

func TestInstallUpdateAndUninstall(t *testing.T) {
	s, o := testInstaller(t)
	keep := []string{"User/saves/slot1/save", "User/profiles/other.toml", "User/notes.txt", "custom/file.txt"}
	for _, name := range keep {
		putTest(t, filepath.Join(s.root, name), name)
	}
	settings := filepath.Join(s.root, configPath)
	putTest(t, settings, `{"volume":"75"}`)
	first := installTest(t, s, o)
	if !first.Enhanced || first.Models || !first.Geometry || first.layers()[0] != "spire-light-full" {
		t.Fatal(first)
	}
	if readTest(t, filepath.Join(s.root, launcherPath)) != "test setup" {
		t.Fatal("missing launcher")
	}
	o.Preset = "lite"
	putTest(t, s.self, "updated setup")
	second := installTest(t, s, o)
	if !slices.Equal(second.layers(), []string{"spire-light-lite", "spire-light-dantooine-haze"}) {
		t.Fatal(second.layers())
	}
	missingTest(t, filepath.Join(s.root, "App/Mods/spire-light-full"))
	if readTest(t, filepath.Join(s.root, launcherPath)) != "updated setup" {
		t.Fatal("old launcher retained")
	}
	doc := readTest(t, settings)
	var values map[string]string
	testOK(t, json.Unmarshal([]byte(doc), &values))
	for key, want := range map[string]string{"volume": "75", "display.shadows": "low", "install.k1": o.K1, "install.tsl": o.K2, "mods.profile.k1": "spire-light"} {
		if values[key] != want {
			t.Errorf("setting %s wanted %q, got %q", key, want, values[key])
		}
	}
	testOK(t, s.uninstall())
	missingTest(t, filepath.Join(s.root, "App"))
	missingTest(t, filepath.Join(s.root, profilePath))
	if readTest(t, settings) != doc {
		t.Fatal("settings changed on uninstall")
	}
	for _, name := range keep {
		if readTest(t, filepath.Join(s.root, name)) != name {
			t.Fatal(name)
		}
	}
	if s.uninstall() == nil {
		t.Fatal("uninstalled twice")
	}
}

func TestModelsPreservedByRequest(t *testing.T) {
	s, o := testInstaller(t)
	src := filepath.Join(filepath.Dir(s.root), "local assets")
	data := make([]byte, 21)
	data[2], data[12], data[14], data[16] = 2, 1, 1, 24
	putTest(t, filepath.Join(src, "pmha01.tga"), string(data))
	o.Inputs = map[string]string{"redrob": src}
	first := installTest(t, s, o)
	if !first.Models || len(first.layers()) != 3 || strings.Contains(readTest(t, filepath.Join(s.root, recordPath)), filepath.Base(src)) {
		t.Fatal("model selection not preserved privately")
	}
	folder := filepath.Join(s.root, modelDir)
	models := snapshotTest(t, folder)
	o.KeepModels = true
	if _, err := s.install(o); err == nil {
		t.Fatal("simultaneous replacement and retention accepted")
	}
	o.Inputs = nil
	o.Preset = "high"
	installTest(t, s, o)
	unchangedTest(t, folder, models)
	o.KeepModels = false
	installTest(t, s, o)
	missingTest(t, folder)
	if readTest(t, filepath.Join(src, "pmha01.tga")) != string(data) {
		t.Fatal("source changed")
	}
}

func TestInspectionFailurePreservesLiveFiles(t *testing.T) {
	s, o := testInstaller(t)
	installTest(t, s, o)
	putTest(t, filepath.Join(s.root, "User/saves/slot"), "save")
	before := snapshotTest(t, s.root)
	fail := errors.New("synthetic KJK failure")
	s.inspect = func(stage string, i installation) error {
		if filepath.Dir(stage) != s.root {
			t.Fatal("inspection must be isolated")
		}
		putTest(t, filepath.Join(stage, "User/saves/slot"), "temp save")
		putTest(t, filepath.Join(stage, configPath), "partial")
		putTest(t, filepath.Join(stage, playerPath), "partial")
		return fail
	}
	o.Preset = "high"
	if _, err := s.install(o); !errors.Is(err, fail) {
		t.Fatalf("expected inspection failure, got %v", err)
	}
	unchangedTest(t, s.root, before)
}

func TestRollbackAfterPartialMove(t *testing.T) {
	root, stage := t.TempDir(), t.TempDir()
	for _, name := range []string{playerPath, profilePath, configPath, "User/saves/slot"} {
		putTest(t, filepath.Join(root, name), "old "+name)
	}
	for _, name := range []string{playerPath, profilePath} {
		putTest(t, filepath.Join(stage, name), "new "+name)
	}
	old, next := snapshotTest(t, root), snapshotTest(t, stage)
	// The missing staged config fails after the application and profile moved.
	if replace(root, stage, []string{"App", profilePath, configPath}) == nil {
		t.Fatal("missing update accepted")
	}
	unchangedTest(t, root, old)
	unchangedTest(t, stage, next)
}

func TestRollbackWithContestedProfile(t *testing.T) {
	for _, name := range []string{"occupied", "replaced"} {
		t.Run(name, func(t *testing.T) {
			root, stage, backup := t.TempDir(), t.TempDir(), t.TempDir()
			var moves []movedPath
			move := func(from, to, part string) {
				a, b := filepath.Join(from, part), filepath.Join(to, part)
				info, err := moveIdentity(a)
				testOK(t, err)
				testOK(t, os.MkdirAll(filepath.Dir(b), 0700))
				testOK(t, moveVacant(a, b))
				moves = append(moves, movedPath{a, b, info})
			}
			for _, p := range []string{playerPath, profilePath, "User/saves/slot"} {
				putTest(t, filepath.Join(root, p), "old "+p)
			}
			putTest(t, filepath.Join(stage, playerPath), "new")
			putTest(t, filepath.Join(stage, profilePath), "new profile")
			for _, p := range []string{"App", profilePath} {
				move(root, backup, p)
				move(stage, root, p)
			}
			dst := filepath.Join(root, profilePath)
			if name == "occupied" {
				putTest(t, filepath.Join(stage, profilePath), "unexpected staged file")
			} else {
				testOK(t, os.Rename(dst, filepath.Join(root, "displaced")))
				putTest(t, dst, "external profile")
			}
			if err := undoMoves(moves); err == nil {
				t.Fatal("partial recovery reported success")
			}
			for path, want := range map[string]string{
				filepath.Join(root, playerPath):        "old " + playerPath,
				filepath.Join(stage, playerPath):       "new",
				filepath.Join(root, "User/saves/slot"): "old User/saves/slot",
				filepath.Join(backup, profilePath):     "old " + profilePath,
			} {
				if readTest(t, path) != want {
					t.Fatal(path)
				}
			}
			if name == "occupied" {
				if readTest(t, dst) != "new profile" || readTest(t, filepath.Join(stage, profilePath)) != "unexpected staged file" {
					t.Fatal("overwritten staged file")
				}
			} else if readTest(t, dst) != "external profile" {
				t.Fatal("external profile moved or overwritten")
			}
		})
	}
}

func TestEnginePatchVersions(t *testing.T) {
	for _, tc := range []struct {
		version, edge string
		accepted      bool
	}{
		{engineVersion, "", true}, {engineVersion, edgePatch, false},
		{edgeVersion, "", false}, {edgeVersion, detailPatch, false},
		{edgeVersion, edgePatch, true}, {"unknown", edgePatch, false},
		{testLens, edgePatch, false}, {testSpeech, edgePatch, false}, {combinedVersion, edgePatch, false}, {controlsVersion, edgePatch, false},
	} {
		t.Run(tc.version+"-"+tc.edge, func(t *testing.T) {
			s, _ := testInstaller(t)
			files := testPlayer(t)
			var m map[string]string
			testOK(t, json.Unmarshal([]byte(files["SPIRE-ENGINE.json"]), &m))
			m["spire"] = tc.version
			if tc.edge != "" {
				m["edges_sha256"] = tc.edge
			}
			body, err := json.Marshal(m)
			testOK(t, err)
			files["SPIRE-ENGINE.json"] = string(body)
			putZip(t, s.data, "engine.zip", files)
			if err = s.data.extract("engine.zip", t.TempDir()); (err == nil) != tc.accepted {
				t.Fatalf("unexpected patch combination result: %v", err)
			}
		})
	}
}

func TestCombinedPatches(t *testing.T) {
	for _, version := range []string{combinedVersion, controlsVersion, guardVersion, progressVersion, voiceCacheVersion, equipmentVersion} {
		t.Run(version, func(t *testing.T) { checkCombinedPatches(t, version) })
	}
}

func checkCombinedPatches(t *testing.T, version string) {
	s, _ := testInstaller(t)
	files := testPlayer(t)
	var doc map[string]string
	testOK(t, json.Unmarshal([]byte(files["SPIRE-ENGINE.json"]), &doc))
	doc["spire"], doc["edges_sha256"] = version, edgePatch
	doc["photo_sha256"], doc["speech_sha256"] = photoPatch, speechPatch
	type change struct{ key, replacement string }
	cases := []change{
		{"", ""}, {"photo_sha256", ""}, {"speech_sha256", ""},
		{"photo_sha256", speechPatch}, {"speech_sha256", photoPatch},
		{"edges_sha256", ""}, {"portraits_sha256", patch}, {"detail_sha256", patch},
		{"spire", edgeVersion}, {"spire", testLens}, {"extra", "true"},
	}
	if version == equipmentVersion {
		doc["equipment_sha256"] = equipmentPatch
		cases = append(cases, change{"equipment_sha256", ""}, change{"equipment_sha256", voiceCachePatch}, change{"spire", voiceCacheVersion})
	} else {
		cases = append(cases, change{"equipment_sha256", equipmentPatch}, change{"spire", equipmentVersion})
	}
	if version == voiceCacheVersion || version == equipmentVersion {
		doc["voice_cache_sha256"] = voiceCachePatch
		cases = append(cases, change{"voice_cache_sha256", ""}, change{"voice_cache_sha256", progressPatch}, change{"spire", progressVersion})
	} else {
		cases = append(cases, change{"voice_cache_sha256", voiceCachePatch}, change{"spire", voiceCacheVersion})
	}
	if version == progressVersion || version == voiceCacheVersion || version == equipmentVersion {
		doc["progress_sha256"] = progressPatch
		cases = append(cases, change{"progress_sha256", ""}, change{"progress_sha256", guardPatch}, change{"spire", guardVersion})
	} else {
		cases = append(cases, change{"progress_sha256", progressPatch}, change{"spire", progressVersion})
	}
	if version == guardVersion || version == progressVersion || version == voiceCacheVersion || version == equipmentVersion {
		doc["guard_sha256"] = guardPatch
		cases = append(cases, change{"guard_sha256", ""}, change{"guard_sha256", controlsPatch}, change{"spire", controlsVersion})
	} else {
		cases = append(cases, change{"guard_sha256", guardPatch}, change{"spire", guardVersion})
	}
	if version == controlsVersion || version == guardVersion || version == progressVersion || version == voiceCacheVersion || version == equipmentVersion {
		doc["controls_sha256"] = controlsPatch
		cases = append(cases, change{"controls_sha256", ""}, change{"controls_sha256", photoPatch}, change{"spire", combinedVersion})
	} else {
		cases = append(cases, change{"controls_sha256", controlsPatch}, change{"spire", controlsVersion})
	}
	for _, tc := range cases {
		key := tc.key
		old, present := doc[key]
		if key != "" {
			if tc.replacement == "" {
				delete(doc, key)
			} else {
				doc[key] = tc.replacement
			}
		}
		body, err := json.Marshal(doc)
		testOK(t, err)
		files["SPIRE-ENGINE.json"] = string(body)
		putZip(t, s.data, "engine.zip", files)
		err = s.data.extract("engine.zip", t.TempDir())
		want := ""
		if key == "" {
			want = version
		}
		if (err == nil) != (key == "") || playerSchema(body, doc["sha256"], true) != want {
			t.Fatalf("unexpected package result for %q: %v", key, err)
		}
		if present {
			doc[key] = old
		} else {
			delete(doc, key)
		}
	}
}

func TestDamagedPackages(t *testing.T) {
	s, o := testInstaller(t)
	installTest(t, s, o)
	before := snapshotTest(t, s.root)
	cases := map[string]func(payload){
		"checksum": func(p payload) { p.sums["full.zip"] = strings.Repeat("0", 64) },
		"missing":  func(p payload) { delete(p.fs.(fstest.MapFS), "haze.zip") },
		"bad zip": func(p payload) {
			bad := []byte("not a zip")
			p.fs.(fstest.MapFS)["engine.zip"] = &fstest.MapFile{Data: bad}
			p.sums["engine.zip"] = fmt.Sprintf("%x", sha256.Sum256(bad))
		},
		"wrong geometry patch": func(p payload) {
			body := testPlayer(t)
			body["SPIRE-ENGINE.json"] = strings.Replace(body["SPIRE-ENGINE.json"], detailPatch, portraitPatch, 1)
			putZip(t, p, "engine.zip", body)
		},
		"metadata": func(p payload) {
			body := testPlayer(t)
			body["SPIRE-ENGINE.json"] = "{}"
			putZip(t, p, "engine.zip", body)
		},
		"engine":           func(p payload) { body := testPlayer(t); body["kjk.exe"] = "other"; putZip(t, p, "engine.zip", body) },
		"license":          func(p payload) { body := testPlayer(t); delete(body, "NOTICE.txt"); putZip(t, p, "engine.zip", body) },
		"extra executable": func(p payload) { body := testPlayer(t); body["extra.exe"] = "extra"; putZip(t, p, "engine.zip", body) },
		"manifest":         func(p payload) { putZip(t, p, "haze.zip", map[string]string{"extra.txt": "test"}) },
		"traversal":        func(p payload) { putZip(t, p, "full.zip", map[string]string{"mod.toml": "x", "../escape.txt": "x"}) },
		"windows path":     func(p payload) { putZip(t, p, "full.zip", map[string]string{"mod.toml": "x", `..\escape.txt`: "x"}) },
	}
	for name, damage := range cases {
		t.Run(name, func(t *testing.T) {
			candidate := s
			candidate.data = payload{fs: fstest.MapFS{}, sums: map[string]string{}}
			for key, v := range s.data.fs.(fstest.MapFS) {
				candidate.data.fs.(fstest.MapFS)[key] = v
				candidate.data.sums[key] = s.data.sums[key]
			}
			damage(candidate.data)
			candidate.inspect = func(string, installation) error { t.Fatal("checked broken payload"); return nil }
			if _, err := candidate.install(o); err == nil {
				t.Fatal("accepted broken payload")
			}
			unchangedTest(t, s.root, before)
		})
	}
}

func TestStandardPayloadSelection(t *testing.T) {
	full := testPlayer(t)
	delete(full, "SPIRE-ENGINE.json")
	full["kjk-save-editor.exe"] = "not needed"
	full["skills/extra.md"] = "not needed"
	files := map[string]string{}
	for name, data := range full {
		files["kjk-v0.26.1-windows-x86_64/"+name] = data
	}
	body := testZip(t, files)
	z, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	testOK(t, err)
	root := t.TempDir()
	testOK(t, extract(z, root, true, false))
	if len(snapshotTest(t, root)) != 5 || readTest(t, filepath.Join(root, "kjk.exe")) != full["kjk.exe"] {
		t.Fatal("unexpected standard files")
	}
	if (payload{sums: map[string]string{"engine.zip": standardSHA}}).patched() {
		t.Fatal("standard player labelled patched")
	}
}

func TestUnknownOrModifiedFiles(t *testing.T) {
	for _, part := range []string{"App/private.txt", recordPath, playerPath, "App/Mods/spire-light-full/mod.toml"} {
		t.Run(filepath.Base(part), func(t *testing.T) {
			s, o := testInstaller(t)
			installTest(t, s, o)
			putTest(t, filepath.Join(s.root, part), "changed")
			before := snapshotTest(t, s.root)
			if _, err := s.install(o); err == nil {
				t.Fatal("overwrote a changed application")
			}
			if s.uninstall() == nil {
				t.Fatal("removed a changed application")
			}
			unchangedTest(t, s.root, before)
		})
	}
}

func TestUserProfileAndSettings(t *testing.T) {
	s, o := testInstaller(t)
	installTest(t, s, o)
	putTest(t, filepath.Join(s.root, configPath), "invalid JSON")
	before := snapshotTest(t, s.root)
	if _, err := s.install(o); err == nil {
		t.Fatal("replaced unreadable settings")
	}
	unchangedTest(t, s.root, before)
	putTest(t, filepath.Join(s.root, configPath), "{}")
	putTest(t, filepath.Join(s.root, profilePath), "user profile")
	before = snapshotTest(t, s.root)
	if _, err := s.install(o); err == nil {
		t.Fatal("replaced custom profile")
	}
	unchangedTest(t, s.root, before)
	testOK(t, s.uninstall())
	if readTest(t, filepath.Join(s.root, profilePath)) != "user profile" {
		t.Fatal("removed custom profile")
	}
}

func TestGamePathsRejected(t *testing.T) {
	s, o := testInstaller(t)
	for _, bad := range []string{"", o.K1, filepath.Join(s.root, "absent")} {
		wrong := o
		wrong.K2 = bad
		if _, err := s.install(wrong); err == nil {
			t.Fatal("accepted invalid game pair")
		}
	}
	missingTest(t, s.root)
	for _, bad := range []string{o.K1, o.K2, filepath.Dir(o.K1), filepath.Join(o.K2, "unrelated")} {
		candidate := s
		candidate.root = bad
		if _, err := candidate.install(o); err == nil {
			t.Fatalf("installed over %s", bad)
		}
	}
}

func TestRejectLinkedParent(t *testing.T) {
	s, o := testInstaller(t)
	alias := filepath.Join(filepath.Dir(s.root), "outside")
	if err := os.Symlink(o.K1, alias); err != nil {
		t.Skipf("symlinks unavailable %v", err)
	}
	s.root = filepath.Join(alias, "new", "app")
	if _, err := s.install(o); err == nil {
		t.Fatal("installed into a game through a linked parent")
	}
}

func TestUnexpectedChangesDuringInspection(t *testing.T) {
	for _, path := range []string{"App/private.txt", profilePath, configPath} {
		t.Run(filepath.Base(path), func(t *testing.T) {
			s, o := testInstaller(t)
			installTest(t, s, o)
			live := filepath.Join(s.root, path)
			s.inspect = func(string, installation) error { putTest(t, live, "new user file"); return nil }
			o.Preset = "lite"
			if _, err := s.install(o); err == nil {
				t.Error("expected concurrent changes to interrupt update")
			}
			if readTest(t, live) != "new user file" {
				t.Error("lost concurrent change")
			}
			missingTest(t, filepath.Join(s.root, "App/Mods/spire-light-lite"))
		})
	}
}

func TestPrivateEnvironment(t *testing.T) {
	t.Setenv("KJK_KOTOR1", "old")
	t.Setenv("KJK_OLD_OPTION", "old")
	t.Setenv("SPIRE_KEEP", "yes")
	s, o := testInstaller(t)
	for _, mode := range []struct {
		enhanced                bool
		preset, geometry, grass string
	}{{false, "balanced", "off", "full"}, {true, "lite", "on", "lite"}} {
		i := installation{options: o, Enhanced: mode.enhanced}
		i.Preset = mode.preset
		env := i.environment(s.root)
		for _, key := range []string{"KJK_KOTOR1=" + o.K1, "KJK_KOTOR2=" + o.K2, "KJK_HOME=" + filepath.Join(s.root, "User"),
			"KJK_SETTINGS=" + filepath.Join(s.root, configPath), "KJK_SAVES=" + filepath.Join(s.root, "User", "saves"),
			"KJK_SPIRE_MODELS=" + mode.geometry, "KJK_SPIRE_GRASS=" + mode.grass, "SPIRE_KEEP=yes"} {
			if !slices.Contains(env, key) {
				t.Errorf("missing %s", key)
			}
		}
		if slices.Contains(env, "KJK_KOTOR1=old") || slices.Contains(env, "KJK_OLD_OPTION=old") {
			t.Fatal("leaked KJK environment")
		}
	}
	if os.Getenv("KJK_KOTOR1") != "old" {
		t.Fatal("global state changed")
	}
}

func TestForeignFilesAndInstalledLauncher(t *testing.T) {
	s, o := testInstaller(t)
	foreign := filepath.Join(s.root, "App", "other.txt")
	putTest(t, foreign, "unrelated")
	before := snapshotTest(t, s.root)
	if _, err := s.install(o); err == nil {
		t.Fatal("installed into foreign application")
	}
	if s.uninstall() == nil {
		t.Fatal("removed foreign application")
	}
	unchangedTest(t, s.root, before)

	s.root += "-new"
	installTest(t, s, o)
	before = snapshotTest(t, s.root)
	s.self = filepath.Join(s.root, launcherPath)
	if _, err := s.install(o); err == nil {
		t.Fatal("updated from running installed launcher")
	}
	if s.uninstall() == nil {
		t.Fatal("removed running installed launcher")
	}
	unchangedTest(t, s.root, before)
}

func TestRejectLinkedProfileDirectory(t *testing.T) {
	s, o := testInstaller(t)
	outside := t.TempDir()
	putTest(t, filepath.Join(outside, "keep"), "existing")
	before := snapshotTest(t, outside)
	testOK(t, os.MkdirAll(filepath.Join(s.root, "User"), 0700))
	if err := os.Symlink(outside, filepath.Dir(filepath.Join(s.root, profilePath))); err != nil {
		t.Skipf("symlinks unavailable %v", err)
	}
	if _, err := s.install(o); err == nil {
		t.Fatal("used external profile path")
	}
	unchangedTest(t, outside, before)
	missingTest(t, filepath.Join(s.root, "App"))
}
