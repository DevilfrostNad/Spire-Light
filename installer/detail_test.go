package main

import (
	"strings"
	"testing"
)

func TestDetailProfiles(t *testing.T) {
	t.Setenv("KJK_SPIRE_DETAIL", "weapons")
	t.Setenv("KJK_SPIRE_MODELS", "on")
	setup, o := testInstaller(t)
	record := installTest(t, setup, o)
	s, err := loadSession(setup.root, record)
	testOK(t, err)
	if s.p.Detail != (modelDetail{}) || !s.p.Geometry {
		t.Fatal("existing installs should retain the old smoothing setting")
	}
	checkEnv := func(state session, detail, smoothing string) {
		t.Helper()
		var got []string
		cmd, err := state.playerCommand()
		testOK(t, err)
		for _, v := range cmd.Environ() {
			key, _, _ := strings.Cut(v, "=")
			if strings.EqualFold(key, "KJK_SPIRE_DETAIL") || strings.EqualFold(key, "KJK_SPIRE_MODELS") {
				got = append(got, v)
			}
		}
		if len(got) != 2 || got[0] != "KJK_SPIRE_MODELS="+smoothing || got[1] != "KJK_SPIRE_DETAIL="+detail {
			t.Fatalf("profile %v, got %v, want %s and %s", state.p.Detail, got, detail, smoothing)
		}
	}
	checkEnv(s, "off", "on")
	for mask := 0; mask < 16; mask++ {
		d := modelDetail{People: mask&1 != 0, Armor: mask&2 != 0, Weapons: mask&4 != 0, Droids: mask&8 != 0}
		var names []string
		for j, key := range []string{"people", "armor", "weapons", "droids"} {
			if mask&(1<<j) != 0 {
				names = append(names, key)
			}
		}
		if mask == 0 {
			names = []string{"off"}
		}
		s.p.Detail = d
		testOK(t, s.store(""))
		restored, err := loadSession(s.root, record)
		testOK(t, err)
		if restored.p.Detail != d || !restored.p.Geometry {
			t.Fatal(restored.p)
		}
		smoothing := "on"
		if d.People {
			smoothing = "off"
		}
		checkEnv(restored, strings.Join(names, ","), smoothing)
		// Dev.16 protects even a clean profile: additional layers may
		// replace a model outside the launcher's character inventory.
		restored.stockGearSupport = true
		if mask != 0 {
			names = append(names, "stock-only")
		}
		checkEnv(restored, strings.Join(names, ","), smoothing)
		restored.base.Enhanced = false
		checkEnv(restored, "off", "off")
	}
	s.p.Detail = modelDetail{}
	checkEnv(s, "off", "on")
	s.p.Geometry = false
	s.p.Detail.Armor = true
	checkEnv(s, "armor", "off")
}
