package main

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"encoding/xml"
	"image/png"
	"testing"
)

func TestWindowsResources(t *testing.T) {
	f, err := pe.NewFile(bytes.NewReader(object()))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sec := f.Section(".rsrc")
	if f.Machine != pe.IMAGE_FILE_MACHINE_AMD64 || sec == nil || len(sec.Relocs) != 13 {
		t.Fatal("expected 13 resources in one x64 COFF section")
	}
	b, err := sec.Data()
	if err != nil {
		t.Fatal(err)
	}
	u32 := binary.LittleEndian.Uint32
	u16 := binary.LittleEndian.Uint16
	for i, r := range sec.Relocs {
		pos := r.VirtualAddress
		if r.Type != 3 || pos%4 != 0 {
			t.Fatal("invalid address fixup")
		}
		start, n := u32(b[pos:]), u32(b[pos+4:])
		payload := b[start : start+n]
		switch i {
		case 10:
			if u16(payload[4:]) != 10 || u16(payload[18:]) != 1 {
				t.Fatal("invalid icon group")
			}
		case 11:
			if int(u16(payload)) != len(payload) || u32(payload[40:]) != 0xfeef04bd ||
				u32(payload[48:]) != 0x10005 || u32(payload[52:]) != 2 ||
				u32(payload[56:]) != 0x10005 || u32(payload[60:]) != 2 ||
				!bytes.Contains(payload, wide("1.5.0-preview.2")) ||
				!bytes.Contains(payload, wide("Spire-Light-Setup-1.5.0-preview.2-x64.exe")) {
				t.Fatal("invalid VS_VERSION_INFO")
			}
		case 12:
			var assembly struct {
				XMLName xml.Name `xml:"assembly"`
			}
			if err := xml.Unmarshal(payload, &assembly); err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{`level="asInvoker"`, ">system</dpiAwareness>"} {
				if !bytes.Contains(payload, []byte(want)) {
					t.Fatal("missing", want)
				}
			}
		default:
			icon, err := png.Decode(bytes.NewReader(payload))
			if err != nil {
				t.Fatal(err)
			}
			size := []int{16, 20, 24, 32, 40, 48, 64, 96, 128, 256}[i]
			if icon.Bounds().Dx() != size || icon.Bounds().Dy() != size {
				t.Fatal("wrong size", i)
			}
		}
	}
}
func TestDevelopmentLabel(t *testing.T) {
	previous := launcherOnly
	defer func() { launcherOnly = previous }()
	launcherOnly = "dev"
	v := versionInfo()
	if !bytes.Contains(v, wide("Spire-Light-Dev.exe")) || !bytes.Contains(v, wide("1.5.0-dev")) || bytes.Contains(v, wide("Spire Light Setup")) {
		t.Fatal("development launcher must not be presented as a release installer")
	}
}
