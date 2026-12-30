package characters

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"path"
)

// Fast K1 header gates matching the 0.8 builder. Actual rendering and
// complete model decoding remain the domain of the engine.
func checkHeader(name string, head []byte, files entries) error {
	size := int64(-1)
	if mdx := files[name[:len(name)-len(path.Ext(name))]+".mdx"]; mdx != nil {
		size = mdx.size
	}
	return ValidateHeader(name, head, files[name].size, size)
}

// ValidateHeader checks the first up to 128 bytes and the declared sizes.
// A negative mdxSize means that there is no companion vertex buffer.
func ValidateHeader(name string, head []byte, size, mdxSize int64) error {
	if size < 0 || int64(len(head)) < min(size, 56) {
		return fmt.Errorf("Не удалось прочитать заголовок %s.", name)
	}
	invalid := fmt.Errorf("Файл %s повреждён или имеет неподдерживаемый формат.", name)
	u16 := func(at int) int64 { return int64(binary.LittleEndian.Uint16(head[at:])) }
	u32 := func(at int) int64 { return int64(binary.LittleEndian.Uint32(head[at:])) }
	switch path.Ext(name) {
	case ".mdl":
		if size < 288 {
			return invalid
		}
		if u32(12) == 4_285_200 || u32(12) == 4_285_872 {
			return fmt.Errorf("Модель %s предназначена для KOTOR II.", name)
		}
		if u32(0) != 0 || u32(4) != size-12 || u32(52) < 196 || u32(52) > size-12-80 {
			return invalid
		}
		if mdxSize != u32(8) {
			return fmt.Errorf("Размер MDX не совпадает с заголовком %s.", name)
		}
	case ".tga":
		if size <= 18 {
			return invalid
		}
		w, h, depth := u16(12), u16(14), int64(head[16])
		if w < 1 || w > 16384 || h < 1 || h > 16384 || head[1] > 1 {
			return invalid
		}
		kind := head[2]
		switch kind {
		case 1, 9:
			if depth != 8 || head[1] != 1 || (head[7] != 16 && head[7] != 24 && head[7] != 32) {
				return invalid
			}
		case 2, 10:
			if depth != 8 && depth != 16 && depth != 24 && depth != 32 {
				return invalid
			}
		case 3, 11:
			if depth != 8 && depth != 16 {
				return invalid
			}
		default:
			return invalid
		}
		palette := int64(head[1]) * u16(5) * ((int64(head[7]) + 7) / 8)
		pixels := w * h
		if kind >= 9 {
			pixels = 1
		}
		if 18+int64(head[0])+palette+pixels*(depth/8) > size {
			return invalid
		}
	case ".tpc":
		if size <= 128 {
			return invalid
		}
		w, h, encoding, levels := u16(8), u16(10), int64(head[12]), int(head[13])
		first := u32(0)
		if w < 1 || w > 16384 || h < 1 || h > 16384 || levels > 16 ||
			!(encoding == 2 || encoding == 4 || encoding == 1 && first == 0) {
			return invalid
		}
		required := int64(128)
		for level := 0; level < max(1, levels); level++ {
			a, b := max(1, w>>level), max(1, h>>level)
			if first != 0 {
				blocks := (a + 3) / 4 * ((b + 3) / 4) * encoding * 4
				if level == 0 {
					if first < blocks {
						return invalid
					}
					blocks = first
				}
				required += blocks
			} else {
				channels := encoding
				if encoding == 2 {
					channels = 3
				}
				required += a * b * channels
			}
		}
		if required > size {
			return invalid
		}
	case ".txi":
		if size > 1<<20 || bytes.HasPrefix(head, []byte("MZ")) || bytes.HasPrefix(head, []byte("\x7fELF")) {
			return invalid
		}
	}
	return nil
}
