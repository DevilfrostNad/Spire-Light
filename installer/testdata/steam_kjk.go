// Stand-in for KJK in TestSteamSessionEXE. It only uses the test's private
// trace directory. The import process restarts its own executable once.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func run(dir string) error {
	args := os.Args[1:]
	if len(args) == 4 && args[0] == "profile" && args[1] == "check" && args[3] == "--json" {
		profile, err := os.ReadFile(args[2])
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, "checked.toml"), profile, 0600); err != nil {
			return err
		}
		_, err = fmt.Printf(`{"status":"ok","game":"k1","layers":%d}`, strings.Count(string(profile), "[[layers]]"))
		return err
	}

	self, err := os.Executable()
	if err != nil {
		return err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	stage, signal := "import", "restart"
	if os.Getenv("SPIRE_TEST_RESTARTED") == "1" {
		stage, signal = "play", "finish"
	}
	env := map[string]string{}
	for _, k := range []string{"SteamAppId", "KJK_HOME", "KJK_SETTINGS", "KJK_SAVES", "KJK_KOTOR1", "KJK_KOTOR2", "KJK_SPIRE_GRASS"} {
		env[k] = os.Getenv(k)
	}
	data, err := json.Marshal(map[string]any{"pid": os.Getpid(), "args": args, "env": env, "cwd": cwd, "exe": self})
	if err != nil {
		return err
	}
	// Publish only complete JSON. Neither stage may signal its own release.
	target := filepath.Join(dir, stage+".json")
	if err := os.WriteFile(target+".tmp", data, 0600); err != nil {
		return err
	}
	if err := os.Rename(target+".tmp", target); err != nil {
		return err
	}
	until := time.Now().Add(45 * time.Second)
	for time.Now().Before(until) {
		if _, err := os.Stat(filepath.Join(dir, "abort")); err == nil {
			return nil
		}
		if _, err := os.Stat(filepath.Join(dir, signal)); err == nil {
			if stage == "play" {
				if os.Getenv("SPIRE_TEST_EXIT") == "41" {
					os.Exit(41)
				}
				return nil
			}
			cmd := exec.Command(self, args...)
			cmd.Env = append(os.Environ(), "SPIRE_TEST_RESTARTED=1")
			if err := cmd.Start(); err != nil {
				return err
			}
			return cmd.Process.Release()
		}
		time.Sleep(25 * time.Millisecond)
	}
	return fmt.Errorf("timed out waiting for %s", signal)
}

func main() {
	dir := os.Getenv("SPIRE_TEST_TRACE")
	if !filepath.IsAbs(dir) {
		os.Exit(2)
	}
	if err := run(dir); err != nil {
		_ = os.WriteFile(filepath.Join(dir, "failure"), []byte(err.Error()), 0600)
		os.Exit(1)
	}
}
