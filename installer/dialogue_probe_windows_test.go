package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// Used only for the opt-in packaged K1 conversation test. Do not copy the
// dialogue to the report. An unchanged line cannot distinguish two installs.
func traskProbe(original, alternate string, index uint32) ([]byte, error) {
	before, err := talkRow(original, index)
	if err != nil {
		return nil, err
	}
	after, err := talkRow(alternate, index)
	if err != nil {
		return nil, err
	}
	if bytes.Equal(before, after) {
		return nil, errors.New("the probe row must differ from the original K1 table")
	}
	return after, nil
}

func talkRow(path string, index uint32) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.New("cannot open the probe table")
	}
	defer f.Close()
	var header [20]byte
	u := binary.LittleEndian.Uint32
	if _, err := f.ReadAt(header[:], 0); err != nil || string(header[:8]) != "TLK V3.0" {
		return nil, errors.New("invalid probe header")
	}
	count, base := u(header[12:]), int64(u(header[16:]))
	if index >= count || count > 2_000_000 || base < 20+40*int64(count) {
		return nil, errors.New("invalid probe index")
	}
	var row [40]byte
	if _, err := f.ReadAt(row[:], 20+40*int64(index)); err != nil || u(row[:])&1 == 0 {
		return nil, errors.New("missing probe text")
	}
	n := u(row[32:])
	if n == 0 || n > 64<<10 {
		return nil, errors.New("invalid probe length")
	}
	data := make([]byte, n)
	if _, err := f.ReadAt(data, base+int64(u(row[28:]))); err != nil {
		return nil, errors.New("truncated probe text")
	}
	return data, nil
}

// KJK 0.26.1 dialogue_view maps each input byte to a Unicode code point
// with char::from. A UTF-8 conversion of the JSON string would change it.
func matchesTalkRow(said string, want []byte) bool {
	i := 0
	for _, r := range said {
		if i >= len(want) || r != rune(want[i]) {
			return false
		}
		i++
	}
	return i > 0 && i == len(want)
}

func TestAlternateTalkProbe(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "one.tlk"), filepath.Join(dir, "two.tlk")
	raw := []byte{0xcf, 0xf0, 0xe8, 0xe2, 0xe5, 0xf2}
	putTest(t, a, string(syntheticTalk([]byte("Check"))))
	putTest(t, b, string(syntheticTalk(raw)))
	want, err := traskProbe(a, b, 0)
	testOK(t, err)
	if !bytes.Equal(raw, want) || !matchesTalkRow("\u00cf\u00f0\u00e8\u00e2\u00e5\u00f2", want) {
		t.Fatal("lost 8-bit dialogue bytes")
	}
	for _, s := range []string{"Check", "Привет", "", "\u00cf", "\u00cf\u00f0\u00e8\u00e2\u00e5\u00f2!"} {
		if matchesTalkRow(s, want) {
			t.Fatal("wrong probe accepted")
		}
	}
	if _, err := traskProbe(a, a, 0); err == nil {
		t.Fatal("same line")
	}
	if _, err := traskProbe(a, b, 1); err == nil {
		t.Fatal("wrong row")
	}
	for _, offset := range []int{0, 16, 20, 48, 52} {
		data := syntheticTalk(raw)
		binary.LittleEndian.PutUint32(data[offset:], map[int]uint32{48: 0xffffffff, 52: 0xffffffff}[offset])
		putTest(t, b, string(data))
		if _, err := traskProbe(a, b, 0); err == nil {
			t.Fatal("invalid probe accepted", offset)
		}
	}
}
