package characters

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"path"
)

// Track the end of the image in the original byte stream. Packets can span
// the 128-byte header read or any later copy buffer. No pixel array is needed.
type tgaImage struct {
	src          io.Reader
	name         string
	offset, next int64
	left         int64
	stride       int64
	tail         [26]byte
}

// ResourceStream replays the header checked by ValidateHeader, followed by
// the rest of the resource. Read through EOF to validate the TGA payload.
func ResourceStream(name string, head []byte, rest io.Reader) io.Reader {
	src := io.MultiReader(bytes.NewReader(head), rest)
	if path.Ext(name) != ".tga" || len(head) < 18 {
		return src
	}
	u16 := func(i int) int64 { return int64(binary.LittleEndian.Uint16(head[i:])) }
	image := &tgaImage{
		src: src, name: name,
		next:   18 + int64(head[0]) + int64(head[1])*u16(5)*((int64(head[7])+7)/8),
		left:   u16(12) * u16(14),
		stride: int64(head[16]) / 8,
	}
	if head[2] < 9 {
		image.next += image.left * image.stride
		image.left = 0
	}
	return image
}

func (im *tgaImage) Read(p []byte) (int, error) {
	n, err := im.src.Read(p)
	data := p[:n]
	// Keep the footer even when a short read cuts through its signature.
	if len(data) >= len(im.tail) {
		copy(im.tail[:], data[len(data)-len(im.tail):])
	} else {
		copy(im.tail[:], im.tail[len(data):])
		copy(im.tail[len(im.tail)-len(data):], data)
	}
	end := im.offset + int64(len(data))
	for im.left > 0 && im.next < end {
		packet := data[im.next-im.offset]
		count := int64(packet&0x7f) + 1
		if count > im.left {
			return n, fmt.Errorf("Пакет RLE выходит за границы TGA в %s. Экспортируйте текстуру заново без сжатия.", im.name)
		}
		im.left -= count
		if packet&0x80 != 0 {
			count = 1
		}
		im.next += 1 + count*im.stride
	}
	im.offset = end
	if err == io.EOF {
		if invalid := im.finish(); invalid != nil {
			return n, invalid
		}
	}
	return n, err
}

func (im *tgaImage) finish() error {
	// A TGA 2.0 footer, extension or developer directory is not pixel data.
	last := im.offset
	if last >= 18+int64(len(im.tail)) && string(im.tail[8:]) == "TRUEVISION-XFILE.\x00" {
		last -= int64(len(im.tail))
		for _, at := range []int{0, 4} {
			if p := binary.LittleEndian.Uint32(im.tail[at:]); p != 0 {
				last = min(last, int64(p))
			}
		}
	}
	if im.left != 0 || im.next > last {
		return fmt.Errorf("Недостаточно данных пикселей TGA в %s. Проверьте исходную текстуру или экспортируйте её заново.", im.name)
	}
	return nil
}
