package discover

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0644); err != nil {
		t.Fatal(err)
	}
}

func gameFiles(t *testing.T, root, data, exe string) string {
	t.Helper()
	base := filepath.Join(root, data)
	if err := os.MkdirAll(filepath.Join(base, "MoDules"), 0755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(base, "CHITIN.key"), "test")
	write(t, filepath.Join(base, "Dialog.TLK"), "test")
	if exe != "" {
		write(t, filepath.Join(root, exe), "test")
	}
	return root
}

func TestSteamDetectionAcrossLibraries(t *testing.T) {
	t.Setenv(first.env, "")
	t.Setenv(second.env, "")
	home := t.TempDir()
	steam := filepath.Join(home, "Steam")
	other := filepath.Join(home, "Другой диск со Steam")
	k1 := gameFiles(t, filepath.Join(steam, "steamapps", "common", first.steamDir), "", "swkotor.exe")
	k2 := gameFiles(t, filepath.Join(other, "steamapps", "common", second.steamDir), "SteamAssets", "SWKOTOR2.exe")
	write(t, filepath.Join(steam, "steamapps", "libraryfolders.vdf"), fmt.Sprintf(`
    // "path" "Z:\\some\\comment"
    "libraryfolders" {
        "0" { "path" %q "apps" { "32370" "123" } }
        "1" { "PATH" %q }
        "2" { "path" "relative" }
    }`, steam, other))
	libs := steamLibraries([]string{"", steam, steam})
	if len(libs) != 2 || libs[0] != steam || libs[1] != other {
		t.Fatalf("unexpected libraries %q", libs)
	}
	if a, b := locate(first, libs, nil), locate(second, libs, nil); a != k1 || b != k2 {
		t.Fatalf("got %q / %q", a, b)
	}
	if err := Validate(k1, k2); err != nil {
		t.Fatal(err)
	}
}

func TestFolderVariants(t *testing.T) {
	root := t.TempDir()
	one := gameFiles(t, filepath.Join(root, "one"), "GameData", "")
	two := gameFiles(t, filepath.Join(root, "two"), "", "")
	if err := os.Mkdir(filepath.Join(two, "StreamVoice"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := Validate(one, two); err != nil {
		t.Fatal(err)
	}
	for _, pair := range [][2]string{{"", two}, {one, one}, {two, one}, {one, "relative"}, {one, root}, {one, filepath.Join(root, "missing")}} {
		if Validate(pair[0], pair[1]) == nil {
			t.Errorf("should refuse %q", pair)
		}
	}
	if err := os.Remove(filepath.Join(two, "Dialog.TLK")); err != nil {
		t.Fatal(err)
	}
	if err := Validate(one, two); err == nil || !strings.Contains(err.Error(), "dialog.tlk") {
		t.Errorf("missing dialog.tlk: %v", err)
	}
}

func TestOldVDFAndCustomManifest(t *testing.T) {
	t.Setenv(second.env, "")
	steam := t.TempDir()
	other := t.TempDir()
	custom := "Old Republic 2"
	k2 := gameFiles(t, filepath.Join(other, "steamapps", "common", custom), "", "swkotor2.exe")
	write(t, filepath.Join(steam, "config", "libraryfolders.vdf"), fmt.Sprintf(`"LibraryFolders" { "1" %q }`, other))
	acf := filepath.Join(other, "steamapps", "appmanifest_208580.acf")
	write(t, acf, fmt.Sprintf(`"AppState" { "installdir" %q }`, custom))
	libs := steamLibraries([]string{steam})
	if got := locate(second, libs, nil); got != k2 {
		t.Fatalf("got %q, want %q", got, k2)
	}
	write(t, acf, `"AppState" { "installdir" "../common/Old Republic 2" }`)
	if got := locate(second, libs, nil); got != "" {
		t.Fatalf("accepted non-local path %q", got)
	}
}

func TestExplicitPaths(t *testing.T) {
	root := t.TempDir()
	one := gameFiles(t, filepath.Join(root, first.gogDir), "", "swkotor.exe")
	two := gameFiles(t, filepath.Join(root, second.gogDir), "", "swkotor2.exe")
	t.Setenv(first.env, one)
	t.Setenv(second.env, two)
	if a, b := Detect(); a != one || b != two {
		t.Fatalf("got %q / %q", a, b)
	}
	t.Setenv(first.env, two)
	if locate(first, nil, []string{root}) != "" {
		t.Fatal("silently replaced an explicit invalid path")
	}
	t.Setenv(first.env, "")
	if locate(first, nil, []string{root}) != one {
		t.Fatal("GOG fallback missing")
	}
}

func TestVDFEscapes(t *testing.T) {
	file := filepath.Join(t.TempDir(), "libraryfolders.vdf")
	write(t, file, `"libraryfolders" { "11" { "path" "D:\\SteamLibrary\\Мои игры" } }`)
	var got string
	vdfFields(file, func(depth int, key, value string) {
		if key == "path" && depth == 2 {
			got = value
		}
	})
	if got != `D:\SteamLibrary\Мои игры` {
		t.Fatalf("bad library %q", got)
	}
}

func TestGraphicsHints(t *testing.T) {
	for name, preset := range map[string]string{
		"":                                   "balanced",
		"Intel(R) UHD Graphics 620":          "lite",
		"AMD Radeon Vega 8 Graphics":         "lite",
		"AMD Radeon 780M Graphics":           "balanced",
		"NVIDIA GeForce RTX 4070 Laptop GPU": "balanced",
		"NVIDIA GeForce RTX 4080 SUPER":      "high",
		"AMD Radeon RX 7900 XTX":             "high",
		"AMD Radeon RX 9070 XT":              "high",
		"NVIDIA GeForce RTX 2060":            "balanced",
	} {
		if got := recommend(name); got != preset {
			t.Errorf("%s: got %s, want %s", name, got, preset)
		}
	}
}

func TestSpireSettings(t *testing.T) {
	for _, preset := range []string{"lite", "balanced", "high"} {
		values := Settings(preset)
		for key, value := range map[string]string{
			"revision": "1", "msaa": "taa", "lighting": "enhanced", "water": "enhanced",
			"pbr": "true", "grass": "true", "rt_reflections": "false", "volumetrics_strength": "1.00",
		} {
			if values["display."+key] != value {
				t.Errorf("%s: expected %s=%s", preset, key, value)
			}
		}
		for key := range values {
			if !strings.HasPrefix(key, "display.") {
				t.Errorf("unexpected setting %s", key)
			}
		}
		reflection, fog := "half", "low"
		if preset == "high" {
			reflection, fog = "full", "high"
		}
		if values["display.ssr"] != reflection || values["display.volumetrics"] != fog {
			t.Errorf("effect mismatch for %s", preset)
		}
		values["display.grass"] = "false"
	}
}
