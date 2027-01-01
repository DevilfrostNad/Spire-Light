package mods

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalEnvironmentPacks(t *testing.T) {
	root := t.TempDir()
	for _, tc := range []struct {
		id, module, manifestSHA, lookSHA string
		add                              func(string) (Entry, error)
	}{
		{ValleyID, "korr_m36aa", "84157884bcfaeeaa0254bddc8673144807f73e82248b6526217abfc65815b365", "13c1788b3965f243e6ee8eb70cc9c45ff6bddf1dcdc015fc79fbb1179027b384", AddValleyHaze},
		{DunesID, "tat_m18aa", "f3c0e146a309011b01f2dbe111e9af48d5a24f4b914ab9cf178794ac6ced8dba", "bceb4cd7c34665d5da3c972360fe33dc30f8025a4b5a3ca47e4d0349b2b3be1f", AddDuneHaze},
		{WalkwayID, "kas_m22ab", "f4bbf8e1c34da65d0bedb02e56c09c0b392991741cacafc7cfdaa5a63753ba59", "11ad709371113249a5a1189dfd8f751768e47b83ea69ffd8883a2480e60042b2", AddWalkwayLight},
		{ShadeID, "kas_m24aa", "d2f60d1313a2ad15b2e7843536ea0010ccd05f198d8f8abc5248ffa8840829ee", "7ccc7a5211124f396f3454a6edc49b6ce79c633aa96b0c27cb814af708ecc08d", AddShadeLight},
	} {
		item, err := tc.add(root)
		check(t, err)
		if !item.Enabled || item.ID != tc.id || item.Version != "0.1.0" {
			t.Fatal(item)
		}
		dir := filepath.Join(root, "User", "Addons", tc.id)
		for name, pin := range map[string]string{"mod.toml": tc.manifestSHA, "looks/" + tc.module + ".toml": tc.lookSHA} {
			b, err := os.ReadFile(filepath.Join(dir, name))
			check(t, err)
			if fmt.Sprintf("%x", sha256.Sum256(b)) != pin {
				t.Fatal("differs from tested K1 look", name)
			}
		}
		files, err := os.ReadDir(filepath.Join(dir, "looks"))
		check(t, err)
		if len(files) != 1 || files[0].Name() != tc.module+".toml" {
			t.Fatal(files)
		}
		check(t, SetEnabled(root, item.ID, false))
		_, err = tc.add(root)
		rejected(t, err)
		data, err := Layers(root)
		check(t, err)
		if strings.Contains(data, tc.id) {
			t.Fatal("disabled ID silently replaced")
		}
		check(t, SetEnabled(root, item.ID, true))
	}
	catalog, err := Catalog(root)
	check(t, err)
	if len(catalog) != 0 {
		t.Fatal("local packs must stay out of remote updates")
	}
	check(t, SetEnabled(root, ValleyID, false))
	check(t, SetEnabled(root, WalkwayID, false))
	data, err := Layers(root)
	check(t, err)
	if strings.Contains(data, ValleyID) || !strings.Contains(data, DunesID) || strings.Contains(data, WalkwayID) || !strings.Contains(data, ShadeID) {
		t.Fatal(data)
	}
	check(t, Remove(root, ValleyID))
	path := filepath.Join(root, "User", "Addons", DunesID, "looks", "tat_m18aa.toml")
	check(t, os.WriteFile(path, []byte("[sky_haze]\n"), 0600))
	if _, err := Layers(root); err == nil {
		t.Fatal("changed look accepted")
	}
}
