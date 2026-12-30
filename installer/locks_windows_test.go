package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Go's default Windows sharing mode permits reads and writes but not
// deletes. Hold a staged settings file open after the old App is moved.
func TestWindowsUpdateLocks(t *testing.T) {
	for _, name := range []string{"temporary", "persistent"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			stage := filepath.Join(root, "staging")
			for _, part := range []string{"App/data.txt", configPath} {
				putTest(t, filepath.Join(root, part), "old")
				putTest(t, filepath.Join(stage, part), "new")
			}
			f, err := os.Open(filepath.Join(stage, configPath))
			testOK(t, err)
			defer f.Close()
			if name == "temporary" {
				timer := time.AfterFunc(180*time.Millisecond, func() { _ = f.Close() })
				defer timer.Stop()
			}
			err = replace(root, stage, []string{"App", configPath})
			want := "new"
			if name == "persistent" {
				if err == nil {
					t.Fatal("locked file replaced")
				}
				want = "old"
			} else {
				testOK(t, err)
			}
			for _, part := range []string{"App/data.txt", configPath} {
				if readTest(t, filepath.Join(root, part)) != want {
					t.Fatal(part)
				}
			}
		})
	}
}

func TestRuntimeDiagnostic(t *testing.T) {
	root := t.TempDir()
	const missing = 0xc0000135
	if !runtimeUnavailable(missing, root) || runtimeUnavailable(missing, "") || runtimeUnavailable(1, root) {
		t.Fatal("incorrect runtime diagnosis")
	}
	putTest(t, filepath.Join(root, "System32", "VCRUNTIME140.dll"), "present")
	if runtimeUnavailable(missing, root) {
		t.Fatal("masked unrelated runtime issue")
	}
}
