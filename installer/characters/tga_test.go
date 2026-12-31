package characters

import (
	"bytes"
	"encoding/binary"
	"io"
	"path/filepath"
	"testing"
	"testing/iotest"
)

func tgaPacket(kind, width, depth, identifier byte, data ...byte) []byte {
	b := make([]byte, 18+int(identifier))
	b[0], b[2], b[12], b[14], b[16] = identifier, kind, width, 1, depth
	return append(b, data...)
}

func withFooter(b []byte, extension, dir uint32) []byte {
	tail := make([]byte, 8)
	binary.LittleEndian.PutUint32(tail, extension)
	binary.LittleEndian.PutUint32(tail[4:], dir)
	return append(append(bytes.Clone(b), tail...), []byte("TRUEVISION-XFILE.\x00")...)
}

func TestTGAPacketBoundaries(t *testing.T) {
	// ID and the first packet straddle the initial 128-byte read.
	mixed := tgaPacket(10, 4, 24, 109, 0x81, 1, 2, 3, 1, 4, 5, 6, 7, 8, 9)
	indexed := tgaPacket(9, 3, 8, 112, 4, 5, 6, 0x82, 0)
	indexed[1], indexed[5], indexed[7] = 1, 1, 24
	for name, b := range map[string][]byte{
		"mixed":       mixed,
		"mixedFooter": withFooter(mixed, 0, 0),
		"indexed":     indexed,
		"gray":        tgaPacket(11, 2, 16, 0, 1, 5, 3, 1, 4),
		"maxRun":      tgaPacket(10, 128, 32, 110, 255, 1, 2, 3, 4),
		"raw":         withFooter(tga(), 0, 0),
		"extension":   withFooter(append(tga(), make([]byte, 495)...), 21, 0),
	} {
		t.Run(name, func(t *testing.T) {
			h := b[:min(128, len(b))]
			must(t, ValidateHeader("test.tga", h, int64(len(b)), -1))
			for _, size := range []int{1, 2, 3, 7, 26, 128, 1024} {
				r := ResourceStream("test.tga", h, iotest.DataErrReader(bytes.NewReader(b[len(h):])))
				var buf bytes.Buffer
				_, err := io.CopyBuffer(struct{ io.Writer }{&buf}, r, make([]byte, size))
				must(t, err)
				if !bytes.Equal(b, buf.Bytes()) {
					t.Fatalf("payload changed with %d-byte reads", size)
				}
			}
		})
	}
}

func TestTGAIncompleteImageNeverInstalled(t *testing.T) {
	for name, b := range map[string][]byte{
		"missingColor": tgaPacket(10, 1, 24, 0, 128, 1, 2),
		"shortRun":     tgaPacket(10, 3, 24, 0, 129, 1, 2, 3),
		"longRun":      tgaPacket(10, 1, 24, 0, 129, 1, 2, 3),
		"longRaw":      tgaPacket(10, 1, 24, 0, 1, 1, 2, 3, 4, 5, 6),
		"splitRaw":     tgaPacket(10, 4, 24, 105, 129, 1, 2, 3, 1, 4, 5, 6, 7, 8),
		"v2Run":        withFooter(tgaPacket(10, 1, 24, 109, 128, 1), 0, 0),
		"v2Raw":        withFooter(tga()[:20], 0, 0),
		"extension":    withFooter(append(tga()[:20], make([]byte, 495)...), 20, 0),
		"developer":    withFooter(append(tga()[:20], 0, 0), 0, 20),
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			in, out := filepath.Join(root, "input.zip"), filepath.Join(root, "out")
			archive(t, in, map[string][]byte{"pmha01.tpc": tpc(), "pmha01_slp.tga": b})
			reject(t, map[string]string{"redrob": in}, out, "TGA в pmha01_slp.tga")
		})
	}
}
