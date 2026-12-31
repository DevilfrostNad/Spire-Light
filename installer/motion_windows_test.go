package main

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"spirelight/discover"
)

func TestSpeechIsOptInAndBoundToTheEngine(t *testing.T) {
	setup, o := testInstaller(t)
	i := installTest(t, setup, o)
	path := filepath.Join(setup.root, "App", "Engine", "SPIRE-ENGINE.json")
	data, err := os.ReadFile(path)
	testOK(t, err)
	var m map[string]string
	testOK(t, json.Unmarshal(data, &m))
	m["edges_sha256"] = edgePatch
	t.Setenv("KJK_SPIRE_SPEECH", "stale")
	t.Setenv("KJK_SPIRE_LIDS", "stale")
	for _, version := range []string{edgeVersion, testLens, testSpeech, testSpeech + "x", combinedVersion, controlsVersion, guardVersion, progressVersion, voiceCacheVersion, equipmentVersion} {
		if version == equipmentVersion {
			m["equipment_sha256"] = equipmentPatch
		}
		if version == voiceCacheVersion || version == equipmentVersion {
			m["voice_cache_sha256"] = voiceCachePatch
		}
		if version == progressVersion || version == voiceCacheVersion || version == equipmentVersion {
			m["progress_sha256"] = progressPatch
		}
		if version == guardVersion || version == progressVersion || version == voiceCacheVersion || version == equipmentVersion {
			m["guard_sha256"] = guardPatch
		}
		if version == controlsVersion || version == guardVersion || version == progressVersion || version == voiceCacheVersion || version == equipmentVersion {
			m["controls_sha256"] = controlsPatch
		}
		if version == controlsVersion || version == combinedVersion || version == guardVersion || version == progressVersion || version == voiceCacheVersion || version == equipmentVersion {
			m["photo_sha256"] = photoPatch
			m["speech_sha256"] = speechPatch
		}
		m["spire"] = version
		body, err := json.Marshal(m)
		testOK(t, err)
		testOK(t, os.WriteFile(path, body, 0600))
		i.Files["Engine/SPIRE-ENGINE.json"], err = fileDigest(path)
		testOK(t, err)
		s, err := loadSession(setup.root, i)
		testOK(t, err)
		if s.guardSupport != (version == guardVersion || version == progressVersion || version == voiceCacheVersion || version == equipmentVersion) {
			t.Fatal("layer guard", version)
		}
		if s.lensSupport != (version == testLens || version == combinedVersion || version == controlsVersion || version == guardVersion || version == progressVersion || version == voiceCacheVersion || version == equipmentVersion) || s.speechSupport != (version == testSpeech || version == combinedVersion || version == controlsVersion || version == guardVersion || version == progressVersion || version == voiceCacheVersion || version == equipmentVersion) {
			t.Fatal("wrong variant", version)
		}
		for bits := 0; bits < 4; bits++ {
			choice := discover.Motion{Speech: bits&1 != 0, Eyelids: bits&2 != 0}
			s.p.Motion = choice
			testOK(t, s.store(""))
			s, err = loadSession(setup.root, i)
			testOK(t, err)
			if s.p.Motion != choice {
				t.Fatal("lost preference")
			}
			cmd, err := s.playerCommand()
			testOK(t, err)
			for key, chosen := range map[string]bool{"KJK_SPIRE_SPEECH": choice.Speech, "KJK_SPIRE_LIDS": choice.Eyelids} {
				want := chosen && s.speechSupport
				found := 0
				for _, assignment := range cmd.Environ() {
					if strings.HasPrefix(assignment, key+"=") {
						found++
						if assignment != key+"=on" {
							t.Fatal(assignment)
						}
					}
				}
				if want != (found == 1) || found > 1 {
					t.Fatal(version, key, bits, found)
				}
			}
			if (s.motionOptions().Description() != "") != (bits != 0 && s.speechSupport) {
				t.Fatal("wrong motion report", version, bits)
			}
		}
	}
}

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
