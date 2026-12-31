package mods

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestManagedCatalogUpdate(t *testing.T) {
	root := t.TempDir()
	input := t.TempDir()
	put := func(version string) {
		check(t, os.WriteFile(filepath.Join(input, "mod.toml"), []byte(strings.ReplaceAll(manifest("sl-hills"), "1.0.0", version)), 0600))
		check(t, os.MkdirAll(filepath.Join(input, "looks"), 0700))
		check(t, os.WriteFile(filepath.Join(input, "looks", "a.toml"), []byte("# "+version), 0600))
	}
	put("1.0.0")
	rejected(t, InstallCatalog(root, input, "other", "1.0.0", false))
	rejected(t, InstallCatalog(root, input, "sl-hills", "2.0.0", false))
	check(t, InstallCatalog(root, input, "sl-hills", "1.0.0", false))
	check(t, SetEnabled(root, "sl-hills", false))
	put("1.1.0")
	check(t, InstallCatalog(root, input, "sl-hills", "1.1.0", true))
	current, e := Catalog(root)
	check(t, e)
	if v := current["sl-hills"]; v.Version != "1.1.0" || v.Enabled {
		t.Fatal(v)
	}
	path, e := VerifiedCatalogPath(root, "sl-hills")
	check(t, e)
	if path != filepath.Join(root, "User/Addons/sl-hills") {
		t.Fatal(path)
	}
	current, e = Catalog(root)
	check(t, e)
	if current["sl-hills"].Enabled {
		t.Fatal("check enabled mod")
	}
	_, e = VerifiedCatalogPath(root, "missing")
	rejected(t, e)
	check(t, SetEnabled(root, "sl-hills", true))
	check(t, os.WriteFile(filepath.Join(root, "User/Addons/sl-hills/looks/a.toml"), []byte("# edited"), 0600))
	_, e = VerifiedCatalogPath(root, "sl-hills")
	rejected(t, e)
	put("1.2.0")
	rejected(t, InstallCatalog(root, input, "sl-hills", "1.2.0", true))
	manual := t.TempDir()
	_, e = Import(manual, input)
	check(t, e)
	_, e = VerifiedCatalogPath(manual, "sl-hills")
	rejected(t, e)
	put("2.0.0")
	rejected(t, InstallCatalog(manual, input, "sl-hills", "2.0.0", true))
	current, e = Catalog(manual)
	check(t, e)
	if len(current) != 0 {
		t.Fatal("adopted user package")
	}
}
