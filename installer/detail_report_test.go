package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLastDetailReport(t *testing.T) {
	root := t.TempDir()
	submit := func(id, log string, player bool) {
		path := filepath.Join(root, "User", "logs", id)
		if player {
			putTest(t, filepath.Join(path, "player"), "")
		}
		putTest(t, filepath.Join(path, "kjk.log"), log)
	}
	get := func() string {
		result, err := lastDetailReport(root)
		testOK(t, err)
		return result
	}
	if get() != noPlayerLog {
		t.Fatal("missing log reported as a session")
	}
	submit("20261229-235900-100", "Spire Light detail previous kind=Head added=15", true)
	submit("20261230-004330-123", `2026-12-30T00:43:31Z  INFO kjk_game::viewer: Spire Light detail N_TraskH kind=Head added=88
Spire Light detail n_traskh kind=Head added=45
Spire Light detail n_other kind=Head added=90
Spire Light detail pmbcs kind=Body added=141
Spire Light detail N_SithSoldier kind=Body added=198
Spire Light detail N_RepSold kind=Body added=279
Spire Light detail P_HK47 kind=Droid added=366
Spire Light detail w_blstrpstl_001 kind=Weapon added=76
Spire Light detail zero kind=Weapon added=0
Spire Light detail unsafe/abc kind=Weapon added=1
Spire Light detail out_of_range kind=Weapon added=769
Spire Light detail extra kind=Weapon added=760 chars
profile C:\private\old.log`, true)
	submit("20261230-004400-781", "Spire Light detail script kind=Head added=800", false)
	submit("20261230-250400-781", "Spire Light detail wrong_hour kind=Head added=800", true)
	before := snapshotTest(t, root)
	got := get()
	unchangedTest(t, root, before)
	for _, field := range []string{"Головы — 2", "n_other   +90", "Броня — 2", "n_sithsoldier   +198", "Одежда — 1", "n_repsold   +279", "Дроиды — 1", "p_hk47   +366", "Оружие — 1", "w_blstrpstl_001   +76"} {
		if !strings.Contains(got, field) {
			t.Fatalf("missing %s in %s", field, got)
		}
	}
	for _, bad := range []string{"private", "unsafe", "script", "previous", "wrong_hour", "zero", "extra", "out_of_range"} {
		if strings.Contains(got, bad) {
			t.Fatal(got)
		}
	}
	submit("20261230-010400-1", "no entries", true)
	if got := get(); !strings.Contains(got, "не подтвердил") || strings.Contains(got, "n_other") {
		t.Fatal(got)
	}
	testOK(t, os.Remove(filepath.Join(root, "User", "logs", "20261230-010400-1", "kjk.log")))
	if got := get(); !strings.Contains(got, "нет журнала") {
		t.Fatal(got)
	}
}

func TestDetailReportRejectsLinkedAndInvalidLogs(t *testing.T) {
	if _, err := readDetailReport(strings.NewReader(strings.Repeat("x", 2<<20)), time.Time{}); err == nil {
		t.Error("a truncated report would be misleading")
	}
	root := t.TempDir()
	target := filepath.Join(root, "other.log")
	putTest(t, target, "Spire Light detail redirected kind=Droid added=888")
	dir := filepath.Join(root, "User", "logs", "20261230-154900-31")
	putTest(t, filepath.Join(dir, "player"), "")
	if os.Symlink(target, filepath.Join(dir, "kjk.log")) != nil {
		t.Skip("no link permission")
	}
	if _, err := lastDetailReport(root); err == nil {
		t.Error("read a redirected log")
	}
}
