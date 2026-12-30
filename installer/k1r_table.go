package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
)

// Match KJK's fmt_odyssey::TwoDa and session::sheets::globals. Unused
// strings in the pool and row labels are not declarations.
func validateK1RTable(raw []byte) error {
	const signature = "2DA V2.b\n"
	bad := errors.New("Таблица globalcat.2da повреждена. Переустановите K1R в чистую копию игры.")
	if !bytes.HasPrefix(raw, []byte(signature)) {
		return errors.New("Для globalcat.2da нужна двоичная таблица 2DA V2.b.")
	}
	if len(raw) > 8<<20 {
		return errors.New("Размер globalcat.2da превышает 8 МБ.")
	}
	data := raw[len(signature):]
	columns, name, kind := 0, -1, -1
	for len(data) > 0 && data[0] != 0 {
		n := bytes.IndexAny(data, "\t\x00")
		if n <= 0 {
			return bad
		}
		if name < 0 && bytes.EqualFold(data[:n], []byte("name")) {
			name = columns
		}
		if kind < 0 && bytes.EqualFold(data[:n], []byte("type")) {
			kind = columns
		}
		columns++
		data = data[n+1:]
	}
	if len(data) < 7 {
		return bad
	}
	if name < 0 || kind < 0 {
		return errors.New("В globalcat.2da нужны столбцы Name и Type.")
	}
	rows := binary.LittleEndian.Uint32(data[1:])
	data = data[5:]
	stride := 2 * columns
	// Each row needs a label separator and one 16-bit offset per column.
	if rows > uint32((len(data)-2)/(stride+1)) {
		return bad
	}
	for range rows {
		n := bytes.IndexAny(data, "\t\x00")
		if n < 0 {
			return bad
		}
		data = data[n+1:]
	}
	end := int(rows) * stride
	if len(data) < end+2 {
		return bad
	}
	// Some patchers write zero for the pool size. KJK reads to EOF.
	pool := data[end+2:]
	last := bytes.LastIndexByte(pool, 0)
	for i := 0; i < end; i += 2 {
		if int(binary.LittleEndian.Uint16(data[i:])) > last {
			return bad
		}
	}
	word := func(row, column int) string {
		offset := int(binary.LittleEndian.Uint16(data[row+2*column:]))
		cell := pool[offset:min(offset+256, len(pool))]
		if n := bytes.IndexByte(cell, 0); n >= 0 {
			return strings.ToLower(string(bytes.TrimSpace(cell[:n])))
		}
		return ""
	}
	var check, talk bool
	for row := 0; row < end; row += stride {
		key := word(row, name)
		if key == "k1cp_xor_spawned" {
			return errors.New("В globalcat.2da обнаружен K1 Community Patch. Выберите отдельную копию игры с K1R без K1CP.")
		}
		// In K1 the last row with a recognized type wins.
		t := word(row, kind)
		switch t {
		case "boolean", "number", "string", "location":
			switch key {
			case "k1r_swoopcheck":
				check = t == "boolean"
			case "k1r_swooptalk":
				talk = t == "boolean"
			}
		}
	}
	if !check || !talk {
		missing := "K1R_SWOOPCHECK"
		if check {
			missing = "K1R_SWOOPTALK"
		}
		return fmt.Errorf("В globalcat.2da нужна переменная %s типа Boolean. Без неё гонка на Тарисе может зависнуть. Переустановите K1R.", missing)
	}
	return nil
}
