package feed

import (
	"bytes"
	"testing"
)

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
