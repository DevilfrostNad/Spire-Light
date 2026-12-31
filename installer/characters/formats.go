package characters

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
)

type textureShape struct {
	w, h       int
	grey, cube bool
}

// Read the layout from the same validated bytes copied into the pack.
// Compressed TPC dimensions are in pixels, not in 4x4 DXT blocks.
func shapeOf(name string, head []byte) textureShape {
	u16 := func(i int) int { return int(binary.LittleEndian.Uint16(head[i:])) }
	switch path.Ext(name) {
	case ".tpc":
		w, h := u16(8), u16(10)
		return textureShape{w: w, h: h, grey: head[12] == 1, cube: h == 6*w}
	case ".tga":
		kind := head[2] &^ 8
		return textureShape{w: u16(12), h: u16(14), grey: kind == 3 || kind == 2 && head[16] == 8}
	}
	return textureShape{}
}

func (files entries) validateMaps() error {
	for _, name := range slices.Sorted(maps.Keys(files)) {
		shape := files[name].shape
		stem := strings.TrimSuffix(name, path.Ext(name))
		base, ok := companionBase(stem)
		if !ok || shape.w == 0 { // includes TXI files
			continue
		}
		diffuse := files.image(base).shape // exact variant checked by validate
		if diffuse.cube || shape.cube {
			return fmt.Errorf("Для карты %s и текстуры %s нужны обычные двумерные изображения.", name, base)
		}
		// Lower resolution companions use the same normalized UV coordinates.
		if shape.w*diffuse.h != shape.h*diffuse.w {
			return fmt.Errorf("Пропорции карты %s (%d×%d) не совпадают с текстурой %s (%d×%d). Выберите карту с тем же соотношением сторон.",
				name, shape.w, shape.h, base, diffuse.w, diffuse.h)
		}
		if shape.grey && (stem == base+"_n" || stem == base+"_rm") {
			return fmt.Errorf("Для карты %s нужны цветовые каналы. Выберите RGB, RGBA, DXT1 или DXT5.", name)
		}
	}
	return nil
}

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
		if strings.HasSuffix(name, "_slp.tga") && (kind != 2 && kind != 10 || depth != 24 && depth != 32 || head[1] != 0) {
			return fmt.Errorf("Для маски %s нужен цветной TGA в формате RGB или RGBA.", name)
		}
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
			return fmt.Errorf("Файл %s повреждён. Недостаточно данных TGA. Экспортируйте текстуру заново.", name)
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
