package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Kill only a dedicated copy of the test executable. The two fake App
// folders are data files created entirely inside the parent's TempDir.
func TestUpgradeStopChild(t *testing.T) {
	n, err := strconv.Atoi(os.Getenv("SPIRE_UNIT_STOP_RENAME"))
	if err != nil || n < 1 || n > 7 {
		t.Skip("subprocess only")
	}
	dir, err := os.Getwd()
	testOK(t, err)
	if readTest(t, filepath.Join(dir, "fixture")) != "temporary upgrade test" {
		t.Fatal("not a fixture")
	}
	root := filepath.Join(dir, "installation")
	stage := filepath.Join(dir, "staged")
	stop := func(from, to string) error {
		if err := moveVacant(from, to); err != nil {
			return err
		}
		n--
		if n == 0 {
			os.Exit(87)
		}
		return nil
	}
	err = replaceUsing(root, stage, []string{profilePath, configPath, prefsPath, "App"}, true, stop)
	t.Fatalf("expected interruption: %v", err)
}

func interruptUpgrade(t *testing.T, step int) string {
	t.Helper()
	dir := t.TempDir()
	putTest(t, filepath.Join(dir, "fixture"), "temporary upgrade test")
	root := filepath.Join(dir, "installation")
	stage := filepath.Join(dir, "staged")
	for folder, version := range map[string]string{root: "old", stage: "new"} {
		for _, rel := range []string{profilePath, prefsPath, playerPath, launcherPath} {
			putTest(t, filepath.Join(folder, rel), version)
		}
		files, err := inventory(filepath.Join(folder, "App"))
		testOK(t, err)
		testOK(t, writeRecord(folder, installation{Product: product, PlayerSHA: files["Engine/kjk.exe"], Files: files, Version: version}))
	}
	putTest(t, filepath.Join(stage, configPath), "new")
	putTest(t, filepath.Join(root, "User/saves/example/save.kjkv"), "my slot")
	putTest(t, filepath.Join(root, runPath), "current profile")
	exe, err := os.Executable()
	testOK(t, err)
	child := exec.Command(exe, "-test.run=^TestUpgradeStopChild$", "-test.count=1")
	child.Env = append(os.Environ(), "SPIRE_UNIT_STOP_RENAME="+strconv.Itoa(step))
	child.Dir = dir
	out, err := child.CombinedOutput()
	var status *exec.ExitError
	if !errors.As(err, &status) || status.ExitCode() != 87 {
		t.Fatalf("step %d: %s %v", step, out, err)
	}
	return root
}

func TestInterruptedUpgradeEveryMove(t *testing.T) {
	for step := 1; step <= 7; step++ {
		t.Run(strconv.Itoa(step), func(t *testing.T) {
			root := interruptUpgrade(t, step)
			if _, err := (installer{root: root}).snapshot(); err == nil {
				t.Fatal("second update accepted")
			}
			testOK(t, recoverUpgrade(root))
			missingTest(t, filepath.Join(root, pendingUpgrade))
			want := "old"
			if step == 7 {
				want = "new"
				if readTest(t, filepath.Join(root, configPath)) != "new" {
					t.Fatal("lost new settings")
				}
			} else {
				missingTest(t, filepath.Join(root, configPath))
			}
			for _, rel := range []string{profilePath, prefsPath, playerPath, launcherPath} {
				if readTest(t, filepath.Join(root, rel)) != want {
					t.Fatal(rel)
				}
			}
			if readTest(t, filepath.Join(root, "User/saves/example/save.kjkv")) != "my slot" || readTest(t, filepath.Join(root, runPath)) != "current profile" {
				t.Fatal("unrelated data changed")
			}
			i, err := readRecord(root)
			testOK(t, err)
			if i.Version != want {
				t.Fatal(i.Version)
			}
			testOK(t, trusted(root, i))
			before := snapshotTest(t, root)
			testOK(t, recoverUpgrade(root))
			unchangedTest(t, root, before)
		})
	}
}

func TestRecoveryKeepsChangesAndRejectsBadJournal(t *testing.T) {
	for _, rel := range []string{prefsPath, pendingUpgrade + "/" + profilePath, pendingUpgrade + "/" + upgradePlan, pendingUpgrade + "/" + launcherPath, pendingUpgrade + "/interrupted/" + profilePath} {
		t.Run(rel, func(t *testing.T) {
			root := interruptUpgrade(t, 6)
			putTest(t, filepath.Join(root, rel), "foreign")
			before := snapshotTest(t, root)
			if recoverUpgrade(root) == nil {
				t.Fatal("accepted changed files")
			}
			unchangedTest(t, root, before)
		})
	}
}

func TestUpgradeJournalOnlyKnowsManagedParts(t *testing.T) {
	sum := strings.Repeat("a", 64)
	a, b := upgradePart{profilePath, sum, sum}, upgradePart{"App", sum, sum}
	if !(upgradeJournal{1, []upgradePart{a, b}}).valid() {
		t.Fatal("invalid baseline")
	}
	for _, p := range []upgradePart{{"../escaped", "", sum}, {"User/saves/slot", "", sum}, {configPath, sum, sum}, {prefsPath, "", ""}, {prefsPath, "bad", sum}, a, b} {
		if (upgradeJournal{1, []upgradePart{a, p, b}}).valid() {
			t.Fatal(p)
		}
	}
}

func TestRecoveryCanResumeAfterRestoringOneFile(t *testing.T) {
	root := interruptUpgrade(t, 6)
	backup := filepath.Join(root, pendingUpgrade)
	path := filepath.Join(root, profilePath)
	dest := filepath.Join(backup, "interrupted", profilePath)
	testOK(t, os.MkdirAll(filepath.Dir(dest), 0700))
	testOK(t, moveVacant(path, dest))
	testOK(t, moveVacant(filepath.Join(backup, profilePath), path))
	testOK(t, recoverUpgrade(root))
	for _, rel := range []string{profilePath, prefsPath, playerPath, launcherPath} {
		if readTest(t, filepath.Join(root, rel)) != "old" {
			t.Fatal(rel)
		}
	}
	missingTest(t, filepath.Join(root, configPath))
}
