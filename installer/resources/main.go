// Run "go run ./resources" from installer/ before building the x64 Windows
// executable. Generates one .rsrc COFF section without rc.exe or an SDK.
package main

import (
	"bytes"
	"debug/pe"
	_ "embed"
	"encoding/binary"
	"fmt"
	"os"
	"unicode/utf16"

	"spirelight/internal/edition"
)

//go:embed spire.manifest
var manifest []byte

type data []byte

func (b *data) put(v any) {
	var err error
	*b, err = binary.Append(*b, binary.LittleEndian, v)
	if err != nil {
		panic(err)
	}
}

func (b *data) align() {
	for len(*b)%4 != 0 {
		*b = append(*b, 0)
	}
}

func wide(s string) data {
	var b data
	b.put(utf16.Encode([]rune(s + "\x00")))
	return b
}

// Every VS_VERSIONINFO block starts on a DWORD boundary. Text lengths count
// UTF-16 code units (including NUL), whereas binary lengths count bytes.
func block(key string, kind uint16, value data, children ...data) data {
	n := len(value)
	if kind == 1 {
		n /= 2
	}
	var b data
	b.put([3]uint16{0, uint16(n), kind})
	b.put(wide(key))
	b.align()
	b.put(value)
	for _, child := range children {
		b.align()
		b.put(child)
	}
	binary.LittleEndian.PutUint16(b, uint16(len(b)))
	return b
}

var launcherOnly string

func versionInfo() data {
	description, file, version := "Spire Light Setup", edition.Setup, edition.Version
	if launcherOnly == "dev" {
		description, file, version = "Spire Light Launcher (development)", "Spire-Light-Dev.exe", "1.5.0-dev"
	}
	var fixed, lang data
	fixed.put([13]uint32{0xfeef04bd, 0x10000, edition.MajorMinor, edition.PatchRevision, edition.MajorMinor, edition.PatchRevision, 0x3f, 2, 0x40004, 1, 0, 0, 0})
	lang.put([2]uint16{0x409, 1200})
	var strings []data
	for _, field := range [][2]string{
		{"CompanyName", "Spire Light contributors"},
		{"FileDescription", description},
		{"FileVersion", version},
		{"InternalName", "SpireLight"},
		{"OriginalFilename", file},
		{"ProductName", "Spire Light"},
		{"ProductVersion", version},
	} {
		strings = append(strings, block(field[0], 1, wide(field[1])))
	}
	return block("VS_VERSION_INFO", 0, fixed,
		block("StringFileInfo", 1, nil, block("040904B0", 1, nil, strings...)),
		block("VarFileInfo", 1, nil, block("Translation", 0, lang)))
}

type resource struct {
	kind, lang uint32
	values     []data
}

func resources() []resource {
	sizes := []int{16, 20, 24, 32, 40, 48, 64, 96, 128, 256}
	var group data
	group.put([3]uint16{0, 1, uint16(len(sizes))})
	var icons []data
	for i, size := range sizes {
		icon := star(size)
		icons = append(icons, icon)
		group.put([4]byte{byte(size), byte(size), 0, 0}) // 0 encodes 256
		group.put([2]uint16{1, 32})
		group.put(uint32(len(icon)))
		group.put(uint16(i + 1))
	}
	return []resource{
		{3, 0, icons},          // RT_ICON
		{14, 0, []data{group}}, // RT_GROUP_ICON, ID 1
		{16, 0x409, []data{versionInfo()}},
		{24, 0, []data{bytes.ReplaceAll(manifest, []byte("\r\n"), []byte("\n"))}},
	}
}

// Directory path: type -> numeric ID -> language -> data descriptor.
// Only descriptor addresses become RVAs. All tree offsets stay relative.
func section() (data, []pe.Reloc) {
	var b data
	directory := func(count int) int {
		start := len(b)
		b = append(b, make([]byte, 16+8*count)...)
		binary.LittleEndian.PutUint16(b[start+14:], uint16(count))
		return start
	}
	entry := func(parent, index int, id, flag uint32) {
		pos := parent + 16 + index*8
		binary.LittleEndian.PutUint32(b[pos:], id)
		binary.LittleEndian.PutUint32(b[pos+4:], flag|uint32(len(b)))
	}
	var reloc []pe.Reloc
	var items []data
	const subdir = 1 << 31
	all := resources()
	root := directory(len(all))
	for i, r := range all {
		entry(root, i, r.kind, subdir)
		ids := directory(len(r.values))
		for j, value := range r.values {
			entry(ids, j, uint32(j+1), subdir)
			lang := directory(1)
			entry(lang, 0, r.lang, 0)
			reloc = append(reloc, pe.Reloc{VirtualAddress: uint32(len(b)), Type: 3}) // IMAGE_REL_AMD64_ADDR32NB
			b.put([4]uint32{0, uint32(len(value)), 0, 0})
			items = append(items, value)
		}
	}
	for i, item := range items {
		binary.LittleEndian.PutUint32(b[reloc[i].VirtualAddress:], uint32(len(b)))
		b.put(item)
		b.align()
	}
	return b, reloc
}

func object() data {
	body, relocations := section()
	var name [8]byte
	copy(name[:], ".rsrc")
	head := pe.FileHeader{Machine: pe.IMAGE_FILE_MACHINE_AMD64, NumberOfSections: 1, NumberOfSymbols: 1}
	sec := pe.SectionHeader32{Name: name, SizeOfRawData: uint32(len(body)),
		NumberOfRelocations: uint16(len(relocations)), Characteristics: 0x40300040}
	sec.PointerToRawData = uint32(binary.Size(head) + binary.Size(sec))
	sec.PointerToRelocations = sec.PointerToRawData + sec.SizeOfRawData
	head.PointerToSymbolTable = sec.PointerToRelocations + uint32(binary.Size(relocations))
	var file data
	file.put(head)
	file.put(sec)
	file.put(body)
	file.put(relocations)
	file.put(pe.COFFSymbol{Name: name, SectionNumber: 1, StorageClass: 3})
	file.put(uint32(4)) // empty string table
	return file
}

func main() {
	// Embed the same cover and interactive comparison used in the documentation.
	for source, dest := range map[string]string{
		"../docs/assets/spire-light.jpg":                 "assets/cover.jpg",
		"../experimental/detail/Spire-Light-Detail.html": "assets/detail.html",
	} {
		data, err := os.ReadFile(source)
		if err != nil {
			panic(err)
		}
		if err = os.WriteFile(dest, data, 0644); err != nil {
			panic(err)
		}
	}

	const target = "spire_windows_amd64.syso"
	b := object()
	if err := os.WriteFile(target, b, 0644); err != nil {
		panic(err)
	}
	fmt.Printf("%s · %d bytes\n", target, len(b))
}
