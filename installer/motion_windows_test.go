package main

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"spirelight/discover"
)

func TestMotionSettingsOnlyAffectRendering(t *testing.T) {
	setup, o := testInstaller(t)
	i := installTest(t, setup, o)
	for _, key := range []string{"KJK_FOOT_PLANT", "KJK_DANGLY", "KJK_LOOSE"} {
		t.Setenv(key, "stale")
	}
	s, err := loadSession(setup.root, i)
	testOK(t, err)
	before := maps.Clone(s.settings)
	for _, style := range []string{"", "collision", "off", "invalid"} {
		for mask := 0; mask < 4; mask++ {
			m := discover.Motion{Feet: style, FreezeCloth: mask&1 != 0, FreezeSway: mask&2 != 0}
			s.p.Motion = m
			testOK(t, s.store(""))
			s, err = loadSession(setup.root, i)
			testOK(t, err)
			if s.p.Motion != m || !maps.Equal(s.settings, before) {
				t.Fatal("motion settings affected another option")
			}
			cmd, err := s.playerCommand()
			testOK(t, err)
			var got, want []string
			for _, entry := range cmd.Environ() {
				k, _, _ := strings.Cut(entry, "=")
				switch strings.ToUpper(k) {
				case "KJK_FOOT_PLANT", "KJK_LOOSE", "KJK_DANGLY":
					got = append(got, entry)
				}
			}
			if style == "collision" || style == "off" {
				want = append(want, "KJK_FOOT_PLANT="+style)
			}
			if m.FreezeCloth {
				want = append(want, "KJK_LOOSE=off")
			}
			if m.FreezeSway {
				want = append(want, "KJK_DANGLY=off")
			}
			slices.Sort(got)
			slices.Sort(want)
			if !slices.Equal(got, want) || (len(want) == 0) != (m.Description() == "") {
				t.Fatal(m, got, want)
			}
		}
	}
}
