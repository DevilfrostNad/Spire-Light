package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
	"time"

	"spirelight/feed"
)

func TestUpgradeStep(t *testing.T) {
	for _, cancelled := range []bool{false, true} {
		ctx, stop := context.WithCancel(context.Background())
		h := newHub(session{}, true)
		done := make(chan error, 1)
		calls := 0
		go func() { done <- h.upgradeStep(ctx, func() { calls++ }) }()
		select {
		case step := <-h.queue:
			if cancelled {
				stop()
			}
			step()
		case <-time.After(5 * time.Second):
			stop()
			t.Fatal("no UI acknowledgement requested")
		}
		select {
		case err := <-done:
			if cancelled && (!errors.Is(err, context.Canceled) || calls != 0) || !cancelled && (err != nil || calls != 1) {
				t.Errorf("cancel %t: calls %d, err %v", cancelled, calls, err)
			}
		case <-time.After(5 * time.Second):
			t.Error("worker kept waiting after UI acknowledgement")
		}
		stop()
	}
}

func TestUpgradeRejectsAndCleans(t *testing.T) {
	for _, cancelled := range []bool{false, true} {
		base, err := filepath.EvalSymlinks(os.TempDir())
		testOK(t, err)
		dir, err := os.MkdirTemp(base, feed.TempPrefix)
		testOK(t, err)
		path := filepath.Join(dir, "Spire-Light-Setup-1.3.0-x64.exe")
		testOK(t, os.WriteFile(path, []byte("not an installer"), 0600))
		h := newHub(session{}, true)
		ctx, stop := context.WithCancel(context.Background())
		if cancelled {
			stop()
		}
		err = h.beginUpgrade(ctx, path, feed.Release{}, nil, func(int, string) {})
		stop()
		if err == nil || errors.Is(err, context.Canceled) != cancelled || len(h.queue) > 0 {
			t.Errorf("unexpected launch stage: %v", err)
		}
		missingTest(t, dir)
	}
}

// Opt in explicitly. The only callback inspects the command and lock.
// It never runs the downloaded file or installs anything on the machine.
func TestStableHandoffNoLaunch(t *testing.T) {
	if os.Getenv("SPIRE_TEST_STABLE") != "1.3.0" {
		t.Skip("requires explicit stable network test")
	}
	ctx, stop := context.WithTimeout(context.Background(), 5*time.Minute)
	defer stop()
	r, err := feed.Check(ctx, "1.2.0")
	testOK(t, err)
	const digest = "41e157c20f89a0c05e29752df37e18783644c04fb2e2745f2ccba63e404fa1c0"
	if !r.Newer || r.Version != "1.3.0" || r.Size != 108444672 || r.SHA256 != digest {
		t.Fatal("reference release changed")
	}
	path, err := feed.Download(ctx, r, nil)
	testOK(t, err)
	defer func() { testOK(t, feed.Cleanup(path)); missingTest(t, path) }()
	calls := 0
	err = withVerifiedInstaller(ctx, path, r, func(cmd *exec.Cmd) error {
		calls++
		if cmd.Path != path || cmd.Dir != filepath.Dir(path) || !slices.Equal(cmd.Args, []string{path, "--apply-release", version, digest}) {
			t.Error("wrong installer handoff")
		}
		checkReadLock(t, path)
		return context.Canceled
	})
	if calls != 1 || !errors.Is(err, context.Canceled) {
		t.Fatalf("unexpected handoff: calls %d, err %v", calls, err)
	}
	t.Log("verified release and read lock, stopped before execution")
}

func checkReadLock(t *testing.T, path string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err == nil {
		f.Close()
		t.Fatal("write access while launching")
	}
	const sharingViolation = syscall.Errno(32)
	if !errors.Is(err, sharingViolation) {
		t.Fatal(err)
	}
}
