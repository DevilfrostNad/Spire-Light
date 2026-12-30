package feed

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestLocalPreviewCleanupOnly(t *testing.T) {
	base, err := tempRoot()
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{"1.4.0-preview.1", "v1.4.0-preview.1", "1.4.0-preview.0", "1.4-preview.1", "1.4.0-preview.1.bak", "1.4.0-beta.1"} {
		dir, err := os.MkdirTemp(base, TempPrefix)
		if err != nil {
			t.Fatal(err)
		}
		defer os.RemoveAll(dir)
		path := filepath.Join(dir, "Spire-Light-Setup-"+v+"-x64.exe")
		if err = os.WriteFile(path, []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := checkPath(path, false); err == nil {
			t.Fatal("allowed as a download", v)
		}
		if v == "1.4.0-preview.1" {
			if err := Cleanup(path); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(dir); !os.IsNotExist(err) {
				t.Fatal("preview was left behind", err)
			}
			continue
		}
		if err := Cleanup(path); err == nil {
			t.Fatal("accepted malformed name", v)
		}
		if _, err := os.Stat(path); err != nil {
			t.Fatal("unexpected removal", v, err)
		}
	}
}

func TestUpgradeFromPreview(t *testing.T) {
	const current = "1.4.0-preview.1"
	for _, next := range []string{"1.4.0", "v1.4.1", "1.5.0"} {
		if !Newer(next, current) {
			t.Fatal(next, current)
		}
	}
	for _, next := range []string{"v1.3.0", "1.3.99", "1.4.0-preview.2", "2.0.0-beta", current} {
		if Newer(next, current) || Newer(current, "1.3.0") {
			t.Fatal(next)
		}
	}
	raw := metadata([]byte("preview migration"), "")
	stable := bytes.ReplaceAll(raw, []byte("1.10.0"), []byte("1.4.0"))
	if r, err := parse(stable, spire, current); err != nil || !r.Newer || !r.approved() {
		t.Fatal(r, err)
	}
	for _, old := range []string{"1.4.0-preview.0", "1.4.0-rc", "1.4.0-preview.1.1", "1.4-preview.1", "0a.4.0-preview.1"} {
		if _, err := parse(stable, spire, old); err == nil {
			t.Fatal(old)
		}
	}
	if _, err := parse(bytes.ReplaceAll(raw, []byte("1.10.0"), []byte(current)), spire, "1.3.0"); err == nil {
		t.Fatal("accepted remote preview")
	}
}
