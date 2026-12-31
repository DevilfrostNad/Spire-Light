package main

import (
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"spirelight/discover"
)

func TestTLKIndexBeyondLanguageSample(t *testing.T) {
	const count = 4002
	data := make([]byte, 20+40*count)
	copy(data, "TLK V3.0")
	u := binary.LittleEndian.PutUint32
	u(data[12:], count)
	u(data[16:], uint32(len(data)))
	// 4000 nonempty sampled entries, then an unused entry and a late line.
	for i := range count {
		at := 20 + 40*i
		u(data[at:], 1)
		u(data[at+32:], 1)
	}
	last := 20 + 40*(count-1)
	u(data[last-40:], 0)
	u(data[last-40+28:], 0xffffffff) // no text flag, ignored by KJK
	data = append(data, 'A')
	p := filepath.Join(t.TempDir(), "dialog.tlk")
	putTest(t, p, string(data))
	info, err := inspectTLK(p)
	testOK(t, err)
	if info.Samples != 4000 || info.Cyrillic || info.UTF8 {
		t.Fatal(info)
	}
	for _, bad := range [][2]uint32{{1, 1}, {2, 0}, {0, 0xffffffff}, {0xffffffff, 1}} {
		u(data[last+28:], bad[0])
		u(data[last+32:], bad[1])
		putTest(t, p, string(data))
		if _, err := inspectTLK(p); err == nil || !strings.Contains(err.Error(), "4001") {
			t.Fatalf("offset and length %v: %v", bad, err)
		}
	}
}

func TestTranslationRecheckedBeforePlay(t *testing.T) {
	setup, o := testInstaller(t)
	record := installTest(t, setup, o)
	s, err := loadSession(setup.root, record)
	testOK(t, err)
	folder := restorationCopy(t)
	s.p.RussianK1 = folder
	s.p.Russian = true
	s.p.UseOverride = false
	// A voice-only translation may have a Western TLK.
	_, err = localization(s.effective().K1, o.K2)
	testOK(t, err)
	before := snapshotTest(t, s.root)
	path := filepath.Join(folder, "dialog.tlk")
	putTest(t, path, string(syntheticTalk([]byte("Hello"))[:61]))
	err = s.prepare(context.Background())
	if err == nil || !strings.Contains(err.Error(), "dialog.tlk") {
		t.Fatal(err)
	}
	unchangedTest(t, s.root, before)
	putTest(t, path, string(syntheticTalk([]byte{0xcf, 0xf0, 0xe8})))
	info, err := localization(s.effective().K1, o.K2)
	testOK(t, err)
	if !info.Cyrillic {
		t.Fatal(info)
	}
}

func TestNestedCampaignData(t *testing.T) {
	setup, o := testInstaller(t)
	record := installTest(t, setup, o)
	s, err := loadSession(setup.root, record)
	testOK(t, err)
	for _, sub := range []string{"GameData", "steamassets"} {
		t.Run(sub, func(t *testing.T) {
			root := t.TempDir()
			data := filepath.Join(root, sub)
			testOK(t, os.Rename(restorationCopy(t), data))
			s.p.RussianK1 = root
			// A stray root TLK must not identify, confirm or reject a nested copy.
			stray := filepath.Join(root, "dialog.tlk")
			putTest(t, stray, string(syntheticTalk([]byte{0xcf, 0xf0, 0xe8})))
			if sub == "steamassets" {
				putTest(t, filepath.Join(root, "GameData", "chitin.key"), "unused")
			}
			got, err := discover.K1DataRoot(root, o.K2)
			testOK(t, err)
			if got != data {
				t.Fatal(got)
			}
			info, err := localization(root, o.K2)
			testOK(t, err)
			if info.Cyrillic || !info.Voice || !info.Movies || !info.Overrides {
				t.Fatal(info)
			}
			want, err := fileDigest(filepath.Join(data, "dialog.tlk"))
			testOK(t, err)
			hash, err := languageSignature(s)
			testOK(t, err)
			if hash != want {
				t.Fatal("hashed a TLK outside the active data folder")
			}
			s.p.RussianK1 = ""
			// Even a root with both files still lacks modules.
			putTest(t, filepath.Join(root, "chitin.key"), "unused")
			before := snapshotTest(t, root)
			testOK(t, s.checkK1R(root))
			unchangedTest(t, root, before)
			testOK(t, os.Mkdir(filepath.Join(root, "modules"), 0700))
			info, err = localization(root, o.K2)
			testOK(t, err)
			if !info.Cyrillic || info.Voice || info.Movies || info.Overrides {
				t.Fatal(info)
			}
			if err := s.checkK1R(root); err == nil || !strings.Contains(err.Error(), "кириллица") {
				t.Fatal(err)
			}
		})
	}
}
