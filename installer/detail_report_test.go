package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDetailReportPreserved(t *testing.T) {
	const detailed = "Spire Light detail N_RepSold kind=Body added=279\n"
	const skipped = "2026-12-30T00:43:31Z  INFO kjk_game::viewer: Spire Light preserved head P_CarthH source=external-or-unknown\r\n" +
		"Spire Light preserved head p_carthh source=external-or-unknown\n" +
		"Spire Light preserved body N_SithSoldier source=external-or-unknown\n" +
		"Spire Light preserved body C_DrdWar source=external-or-unknown\n" +
		"INFO kjk_game::viewer: Spire Light preserved weapon W_BlstrPstl_001 source=external-or-unknown\t\n" +
		"Spire Light preserved weapon w_blstrpstl_001 source=external-or-unknown"
	report := func(log string) string {
		t.Helper()
		result, err := readDetailReport(strings.NewReader(log), time.Time{})
		testOK(t, err)
		return result
	}
	old := report(detailed)
	both := report(detailed + skipped)
	if !strings.HasPrefix(both, old+"\n\n") || !strings.Contains(old, "Одежда — 1   ·   n_repsold   +279") {
		t.Fatal(both)
	}
	only := report(skipped)
	if !strings.Contains(only, "нет записей о добавлении вершин") {
		t.Fatal(only)
	}
	for _, field := range []string{"Источник внешний или неизвестный", "Головы — 1   ·   p_carthh",
		"Тела — 2   ·   n_sithsoldier", "Оружие — 1   ·   w_blstrpstl_001"} {
		if !strings.Contains(only, field) || !strings.Contains(both, field) {
			t.Fatalf("missing %q in %s or %s", field, only, both)
		}
	}
	for _, bad := range []string{"Броня", "Дроиды", "Одежда", "+", "не подтвердил", "c_drdwar"} {
		if strings.Contains(only, bad) {
			t.Fatal(only)
		}
	}
}

func TestDetailReportIgnoresUnknownPreservedEvents(t *testing.T) {
	const legacy = "Spire Light detail n_traskh kind=Head added=76\n"
	junk := `Spire Light preserved armor n_sithsoldier source=external-or-unknown
Spire Light preserved droid c_drdprot source=external-or-unknown
Spire Light preserved head n_traskh source=external
Spire Light preserved body x source=unknown
Spire Light preserved weapon x source=external-or-unknown more
Spire Light preserved weapon W_001
Spire Light preserved head C:\private\id source=external-or-unknown
Spire Light preserved body ../private source=external-or-unknown
Spire Light preserved head 123456789012345678901234567890123 source=external-or-unknown
INFO script: Spire Light preserved head secret source=external-or-unknown
Spire Light preserved weapon имя source=external-or-unknown`
	for _, old := range []string{"", legacy} {
		want, err := readDetailReport(strings.NewReader(old), time.Time{})
		testOK(t, err)
		got, err := readDetailReport(strings.NewReader(old+junk), time.Time{})
		testOK(t, err)
		if got != want || strings.Contains(got, "Источник внешний") {
			t.Fatal(got)
		}
	}
}

func TestDetailReportPreservedLimit(t *testing.T) {
	var log strings.Builder
	for i := 0; i < 8192; i++ {
		fmt.Fprintf(&log, "Spire Light preserved body model_%d source=external-or-unknown\n", i)
	}
	log.WriteString("Spire Light preserved body MODEL_0 source=external-or-unknown\n")
	result, err := readDetailReport(strings.NewReader(log.String()), time.Time{})
	testOK(t, err)
	if len(result) > 1024 || !strings.Contains(result, "Тела — 8192   ·   model_0") {
		t.Fatal("expected a bounded list of examples", len(result))
	}
	log.WriteString("Spire Light detail other kind=Head added=1")
	if got, err := readDetailReport(strings.NewReader(log.String()), time.Time{}); err == nil || got != "" {
		t.Fatal("accepted more than 8192 unique records")
	}
}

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
