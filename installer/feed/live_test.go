package feed

import (
	"context"
	"os"
	"testing"
	"time"
)

// Opt-in transport check for a named stable release. No execution, launch
// arguments, local game data or installation paths are involved.
func TestStableDownloadOnly(t *testing.T) {
	version := os.Getenv("SPIRE_TEST_STABLE")
	if version == "" {
		t.Skip("requires a specific stable version and GitHub access")
	}
	if version != "1.3.0" {
		t.Fatal("this test compares 1.2.0 and 1.5 Preview 1 against 1.3.0")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	preview, err := Check(ctx, "1.5.0-preview.1")
	if err != nil {
		t.Fatal(err)
	}
	if preview.Version != version || preview.Newer || preview.approved() {
		t.Fatal("unexpected stable release or downgrade")
	}
	old, err := Check(ctx, "1.2.0")
	if err != nil {
		t.Fatal(err)
	}
	if !old.approved() || old.Version != version || old.SHA256 != preview.SHA256 || old.Size != preview.Size {
		t.Fatal("unexpected update candidate")
	}
	// Compare GitHub metadata to the independently fetched v1.3.0 SHA256SUMS.
	const digest = "41e157c20f89a0c05e29752df37e18783644c04fb2e2745f2ccba63e404fa1c0"
	if old.SHA256 != digest || old.Size != 108444672 || old.Name != "Spire-Light-Setup-1.3.0-x64.exe" {
		t.Fatal("stable asset differs from the reference release")
	}
	t.Log("verified candidate", old.Version, old.Name, old.Size, old.SHA256)
	path, err := Download(ctx, old, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := Cleanup(path); err != nil {
			t.Error(err)
		}
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Error("temporary download remains")
		}
	}()
	if err := Verify(ctx, old, path); err != nil {
		t.Fatal(err)
	}
	t.Log("verified downloaded bytes without execution")
}
