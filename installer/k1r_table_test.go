package main

import (
	"bytes"
	"encoding/binary"
	"strconv"
	"testing"
)

func k1rTableFixture(rows ...[2]string) []byte {
	out := []byte("2DA V2.b\nName\tType\t\x00")
	out = binary.LittleEndian.AppendUint32(out, uint32(len(rows)))
	for i := range rows {
		out = append(strconv.AppendInt(out, int64(i), 10), '\t')
	}
	var pool []byte
	offsets := map[string]uint16{}
	for _, row := range rows {
		for _, value := range row {
			offset, ok := offsets[value]
			if !ok {
				offset = uint16(len(pool))
				offsets[value] = offset
				pool = append(append(pool, value...), 0)
			}
			out = binary.LittleEndian.AppendUint16(out, offset)
		}
	}
	out = binary.LittleEndian.AppendUint16(out, uint16(len(pool)))
	return append(out, pool...)
}

func TestK1RTable(t *testing.T) {
	check := [2]string{"K1R_SWOOPCHECK", "Boolean"}
	talk := [2]string{"K1R_SWOOPTALK", "Boolean"}
	wrong := [2]string{"k1r_swoopcheck", "Number"}
	ok := k1rTableFixture(check, talk)
	// Both separators, mixed-case columns in reverse order, shared offsets
	// and a zero size for the string pool are all supported by KJK.
	reversed := k1rTableFixture([2]string{"bOoLeAn", " k1r_swoopcheck "}, [2]string{"bOoLeAn", "K1R_SwoopTalk"})
	copy(reversed[9:], "tYpE\x00nAmE\x00\x00")
	copy(reversed[24:], "0\x001\x00")
	clear(reversed[36:38])
	for _, raw := range [][]byte{
		ok, reversed, k1rTableFixture(wrong, check, talk),
		k1rTableFixture(check, talk, [2]string{talk[0], "****"}),
		append(bytes.Clone(ok), "K1CP_XOR_SPAWNED\x00"...),
	} {
		if err := validateK1RTable(raw); err != nil {
			t.Fatal(err)
		}
	}
	for label, raw := range map[string][]byte{
		"text":        []byte("2DA V2.0\nName\tType\n0 K1R_SWOOPCHECK Boolean\n1 K1R_SWOOPTALK Boolean\n"),
		"no type":     bytes.Replace(ok, []byte("Type"), []byte("Fake"), 1),
		"no check":    k1rTableFixture(talk),
		"no talk":     k1rTableFixture(check),
		"other type":  k1rTableFixture(check, talk, wrong),
		"community":   k1rTableFixture(check, talk, [2]string{"k1cp_xor_spawned", "Boolean"}),
		"unused text": append(k1rTableFixture(talk), "K1R_SWOOPCHECK\x00"...),
		"substring":   k1rTableFixture(talk, [2]string{"K1R_SWOOPCHECK_EXTRA", "Boolean"}),
	} {
		if validateK1RTable(raw) == nil {
			t.Errorf("accepted %s", label)
		}
	}
	for i := range ok {
		if validateK1RTable(ok[:i]) == nil {
			t.Fatalf("accepted table truncated at %d", i)
		}
	}
	for _, i := range []int{20, 28} {
		broken := bytes.Clone(ok)
		binary.LittleEndian.PutUint32(broken[i:], ^uint32(0))
		if validateK1RTable(broken) == nil {
			t.Fatalf("accepted malformed table at %d", i)
		}
	}
}
