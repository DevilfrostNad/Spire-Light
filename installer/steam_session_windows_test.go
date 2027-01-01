package main

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"syscall"
	"testing"
	"time"
)

// Use the very same setup image that ships as the installed launcher. Only
// the games and engine are synthetic. No Steam client, shortcuts or downloads.
func TestSteamSessionEXE(t *testing.T) {
	setup := os.Getenv("SPIRE_SETUP_EXE")
	if setup == "" {
		t.Skip("requires the built setup program")
	}
	if !filepath.IsAbs(setup) {
		t.Fatal("SPIRE_SETUP_EXE must be an absolute path")
	}
	s, o := testInstaller(t)
	tmp, err := filepath.EvalSymlinks(filepath.Dir(s.root))
	testOK(t, err)
	local := filepath.Join(tmp, "Локальные данные")
	s.self, s.root = setup, filepath.Join(local, "SpireLight")
	testOK(t, os.MkdirAll(local, 0700))
	// Exercise quoting of the expanded %command% argument as well.
	base := filepath.Join(tmp, "Мои игры", "steamapps", "common", "swkotor")
	testOK(t, os.CopyFS(base, os.DirFS(o.K1)))
	o.K1 = base
	before := snapshotTest(t, base)
	t.Cleanup(func() { unchangedTest(t, base, before) })

	player := filepath.Join(tmp, "player.exe")
	buildCtx, stopBuild := context.WithTimeout(context.Background(), 2*time.Minute)
	defer stopBuild()
	build := exec.CommandContext(buildCtx, "go", "build", "-buildvcs=false", "-ldflags=-H=windowsgui",
		"-o", player, "./testdata/steam_kjk.go")
	build.Env = append(os.Environ(), "GOPROXY=off", "GOTOOLCHAIN=local", "CGO_ENABLED=0")
	if data, err := build.CombinedOutput(); err != nil {
		t.Fatalf("building test KJK: %v\n%s", err, data)
	}
	// Package the test executable before installation so the production
	// engine digest check and the installed file inventory both stay active.
	files := testPlayer(t)
	files["kjk.exe"] = readTest(t, player)
	var meta map[string]string
	testOK(t, json.Unmarshal([]byte(files["SPIRE-ENGINE.json"]), &meta))
	hash, err := fileDigest(player)
	testOK(t, err)
	meta["sha256"] = hash
	doc, err := json.Marshal(meta)
	testOK(t, err)
	files["SPIRE-ENGINE.json"] = string(doc)
	putZip(t, s.data, "engine.zip", files)
	record := installTest(t, s, o)
	state, err := loadSession(s.root, record)
	testOK(t, err)
	// Make the session distinguishable from the installation defaults.
	state.p.AutoCheck, state.p.Haze, state.p.Preset = false, false, "lite"
	testOK(t, state.store(""))
	profile, err := state.layers("")
	testOK(t, err)
	for _, status := range []int{0, 41} {
		t.Run("exit-"+strconv.Itoa(status), func(t *testing.T) {
			testSteamHandoff(t, s.root, o, profile, status)
		})
	}
}

func testSteamHandoff(t *testing.T, root string, o options, profile string, status int) {
	trace := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(root, launcherPath), "--steam-k1", filepath.Join(o.K1, "swkotor.exe"))
	cmd.Dir = o.K1
	cmd.Env = append(os.Environ(), "LOCALAPPDATA="+filepath.Dir(root), "SteamAppId=32370", "SteamGameId=",
		"SPIRE_TEST_TRACE="+trace, "SPIRE_TEST_RESTARTED=0", "SPIRE_TEST_EXIT="+strconv.Itoa(status), "KJK_SAVES=stale")
	// No captured pipes: an inherited pipe could make Wait block even when
	// the launcher has already exited and Steam would stop counting time.
	cmd.Stderr = os.Stderr
	testOK(t, cmd.Start())
	done := make(chan struct{})
	var result error
	go func() {
		result = cmd.Wait()
		close(done)
	}()
	var players []syscall.Handle
	defer func() {
		_ = os.WriteFile(filepath.Join(trace, "abort"), nil, 0600)
		cancel()
		<-done
		for _, h := range players {
			_, _ = syscall.WaitForSingleObject(h, 5000)
			_ = syscall.CloseHandle(h)
		}
	}()

	session := filepath.Join(root, runPath)
	user := filepath.Join(root, "User")
	wantEnv := map[string]string{
		"SteamAppId": "32370", "KJK_KOTOR1": o.K1, "KJK_KOTOR2": o.K2,
		"KJK_HOME": user, "KJK_SETTINGS": filepath.Join(root, configPath),
		"KJK_SAVES": filepath.Join(user, "saves"), "KJK_SPIRE_GRASS": "lite",
	}
	await := func(stage string) syscall.Handle {
		t.Helper()
		var event struct {
			PID      uint32
			Exe, Cwd string
			Args     []string
			Env      map[string]string
		}
		path := filepath.Join(trace, stage+".json")
		for {
			if b, err := os.ReadFile(filepath.Join(trace, "failure")); err == nil {
				t.Fatalf("test KJK failed at %s: %s", stage, b)
			}
			data, err := os.ReadFile(path)
			if err == nil {
				testOK(t, json.Unmarshal(data, &event))
				break
			}
			// The test player renames a complete event into place. On Windows,
			// the new name can be visible before the rename handle closes.
			// Retry only a sharing violation within the existing deadline.
			const sharingViolation = syscall.Errno(32)
			if !os.IsNotExist(err) && !errors.Is(err, sharingViolation) {
				t.Fatal(err)
			}
			select {
			case <-done:
				t.Fatalf("launcher exited before %s: %v", stage, result)
			case <-ctx.Done():
				t.Fatalf("timed out waiting for %s", stage)
			case <-time.After(25 * time.Millisecond):
			}
		}
		h, err := syscall.OpenProcess(syscall.SYNCHRONIZE|syscall.PROCESS_QUERY_INFORMATION, false, event.PID)
		testOK(t, err)
		players = append(players, h)
		if !slices.Equal(event.Args, []string{"--game", "k1", "--profile", session}) ||
			!maps.Equal(event.Env, wantEnv) || event.Cwd != user || event.Exe != filepath.Join(root, playerPath) {
			t.Fatalf("unexpected %s session: %+v", stage, event)
		}
		return h
	}
	assertWaiting := func(stage string, player syscall.Handle) {
		t.Helper()
		select {
		case <-done:
			t.Fatalf("launcher returned while KJK was in %s: %v", stage, result)
		case <-time.After(time.Second):
		}
		status, err := syscall.WaitForSingleObject(player, 0)
		testOK(t, err)
		if status != syscall.WAIT_TIMEOUT {
			t.Fatalf("test KJK exited before release at %s", stage)
		}
	}
	awaitExit := func(h syscall.Handle, expected int) {
		t.Helper()
		status, err := syscall.WaitForSingleObject(h, 10000)
		testOK(t, err)
		if status != syscall.WAIT_OBJECT_0 {
			t.Fatal("test KJK did not exit after release")
		}
		var code uint32
		testOK(t, syscall.GetExitCodeProcess(h, &code))
		if int(code) != expected {
			t.Fatalf("test KJK exited with code %d, want %d", code, expected)
		}
	}

	first := await("import")
	if readTest(t, filepath.Join(trace, "checked.toml")) != profile || readTest(t, session) != profile {
		t.Fatal("Steam startup did not check and publish the selected session")
	}
	assertWaiting("import", first)
	putTest(t, filepath.Join(trace, "restart"), "")
	second := await("play")
	awaitExit(first, 0)
	assertWaiting("play after restart", second)
	putTest(t, filepath.Join(trace, "finish"), "")
	awaitExit(second, status)
	select {
	case <-done:
		if ctx.Err() != nil || cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != status {
			t.Fatalf("expected the last KJK's exit status %d, got %v (%v)", status, cmd.ProcessState, result)
		}
	case <-ctx.Done():
		t.Fatal("launcher did not exit after the final KJK session")
	}
}
