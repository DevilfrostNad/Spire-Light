package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLauncherPacks(t *testing.T) {
	setup, o := testInstaller(t)
	record := installTest(t, setup, o)
	s, err := loadSession(setup.root, record)
	testOK(t, err)
	if s.settings["game.combat_mode"] != classic || !s.p.AutoCheck {
		t.Fatal("incorrect defaults")
	}
	base, err := s.layers("")
	testOK(t, err)
	if !strings.Contains(base, "App/Mods/spire-light-full") {
		t.Fatal(base)
	}
	s.p.Preset = "lite"
	s.p.Haze = false
	s.settings["game.combat_mode"] = "ja"
	s.settings["install.ja"] = filepath.Join(s.root, "JA")
	body, err := s.layers("")
	testOK(t, err)
	if strings.Contains(body, "haze") || !strings.Contains(body, "App/Variants/spire-light-lite") {
		t.Fatal(body)
	}
	s.p.AutoCheck = false
	testOK(t, s.store(body))
	s, err = loadSession(setup.root, record)
	testOK(t, err)
	if s.p.Haze || s.p.AutoCheck || s.effective().Preset != "lite" || s.settings["game.combat_mode"] != "ja" {
		t.Fatal("profile reset")
	}
	testOK(t, checkProfile(setup.root, record))
	putTest(t, filepath.Join(setup.root, runPath), "mine")
	if s.store(body) == nil || readTest(t, filepath.Join(setup.root, runPath)) != "mine" {
		t.Fatal("foreign profile lost")
	}
}

func TestCharacterImportAndReset(t *testing.T) {
	setup, o := testInstaller(t)
	record := installTest(t, setup, o)
	s, err := loadSession(setup.root, record)
	testOK(t, err)
	src := filepath.Join(filepath.Dir(setup.root), "models")
	putTest(t, filepath.Join(src, "pmha01.tga"), string([]byte{0, 0, 2, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 1, 0, 24, 0, 16, 32, 64}))
	testOK(t, s.changeModels(map[string]string{"redrob": src}, nil))
	if s.p.Geometry || !s.p.Characters || !s.p.LocalModels {
		t.Fatal("model flags")
	}
	layers, err := s.layers("")
	testOK(t, err)
	if !strings.Contains(layers, "User/Characters") {
		t.Fatal(layers)
	}
	foreign := filepath.Join(setup.root, localPack, "mine.txt")
	putTest(t, foreign, "mine")
	if s.changeModels(nil, nil) == nil || readTest(t, foreign) != "mine" {
		t.Fatal("unknown files removed")
	}
	testOK(t, os.Remove(foreign))
	testOK(t, s.changeModels(nil, nil))
	missingTest(t, filepath.Join(setup.root, localPack))
	testOK(t, checkProfile(setup.root, record))
}

func syntheticTalk(text []byte) []byte {
	data := make([]byte, 60)
	copy(data, "TLK V3.0")
	u := binary.LittleEndian.PutUint32
	u(data[12:], 1)
	u(data[16:], 60)
	u(data[20:], 1)
	u(data[52:], uint32(len(text)))
	return append(data, text...)
}
func TestCyrillicSampleAndMedia(t *testing.T) {
	setup, o := testInstaller(t)
	record := installTest(t, setup, o)
	s, err := loadSession(setup.root, record)
	testOK(t, err)
	alt := filepath.Join(filepath.Dir(s.root), "KOTOR локализация")
	for _, file := range []string{"chitin.key", "modules/demo.rim", "streamwaves/room/voice.wav", "Movies/demo.bik", "Override/font.tga", "swkotor.exe"} {
		putTest(t, filepath.Join(alt, file), "synthetic")
	}
	file := filepath.Join(alt, "dialog.tlk")
	for _, v := range []struct {
		text        []byte
		ru, unicode bool
	}{{[]byte{0xcf, 0xf0, 0xe8, 0xe2, 0xe5, 0xf2}, true, false}, {[]byte("Hello"), false, false}, {[]byte("Привет"), false, true}} {
		putTest(t, file, string(syntheticTalk(v.text)))
		got, err := localization(alt, o.K2)
		testOK(t, err)
		if got.Cyrillic != v.ru || got.UTF8 != v.unicode || !got.Voice || !got.Movies || !got.Overrides {
			t.Fatal(got)
		}
	}
	bad := syntheticTalk([]byte("abcd"))
	binary.LittleEndian.PutUint32(bad[48:], 0xffffffff)
	putTest(t, file, string(bad))
	if _, err := inspectTLK(file); err == nil {
		t.Fatal("invalid offset accepted")
	}
	s.p.RussianK1 = alt
	s.p.UseOverride = true
	if s.effective().K1 != o.K1 {
		t.Fatal("premature switch")
	}
	s.p.Russian = true
	if s.effective().K1 != alt {
		t.Fatal("wrong root")
	}
	profile, err := s.layers("")
	testOK(t, err)
	if !strings.Contains(profile, "name = \"override\"\nenabled = true") || !strings.Contains(profile, "name = \"workshop\"\nenabled = false") {
		t.Fatal(profile)
	}
}
func TestOnlyStableSetup(t *testing.T) {
	for _, v := range []struct {
		tag       string
		ok, newer bool
	}{{"v1.0.0", true, false}, {"v1.1.0", true, false}, {"v1.10.0", true, true}, {"v2.0.0", true, true}, {"v1.1.1-beta", false, false}, {"spire-engine-1.0.0", false, false}} {
		src := fmt.Sprintf(`{"tag_name":%q,"assets":[{"state":"uploaded","name":"Spire-Light-Setup-%s-x64.exe"}]}`, v.tag, v.tag[1:])
		result, err := releaseInfo(strings.NewReader(src))
		if (err == nil) != v.ok || result.Newer != v.newer {
			t.Fatal(v.tag, result, err)
		}
		for _, field := range []string{"draft", "prerelease"} {
			if _, err := releaseInfo(strings.NewReader(`{"` + field + `":true,` + src[1:])); err == nil {
				t.Fatal(field)
			}
		}
	}
	if _, err := releaseInfo(strings.NewReader(`{"tag_name":"v9.0.0"}`)); err == nil {
		t.Fatal("missing installer accepted")
	}
}
