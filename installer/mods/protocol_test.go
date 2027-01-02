package mods

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProtocolTextures(t *testing.T) {
	dir := t.TempDir()
	path := func(name string) string { return filepath.Join(dir, "OvErRiDe", name) }
	pins := make(map[string]pinnedFile)
	for i := 1; i <= 4; i++ {
		data := []byte{byte(i)}
		pins[fmt.Sprintf("c_drdprot0%d.tga", i)] = pinnedFile{1, fmt.Sprintf("%x", sha256.Sum256(data))}
	}
	assert := func(paused bool, want string) {
		t.Helper()
		got, note, err := protocolTextures(dir, pins)
		check(t, err)
		if got != paused || !strings.Contains(note, want) || (want == "" && note != "") || strings.Contains(note, "SHA-256") != paused {
			t.Fatalf("pause=%v, report=%q, want %v / %q", got, note, paused, want)
		}
	}
	for _, name := range []string{"c_drdprot01.txi", "C_DrdProt02_n.tga", "C_DrdProt03.mdl", "C_DrdProt05.tga", "nested/C_DrdProt04.tga"} {
		write(t, path(name), pixel)
	}
	assert(false, "")
	write(t, path("C_DrdProt01.TGA"), []byte{1})
	write(t, path("C_DrdProt03.tGA"), []byte{3})
	assert(false, "C_DrdProt01, C_DrdProt03. Порядок")
	write(t, path("C_DrdProt02.tga"), []byte{2})
	write(t, path("C_DrdProt04.TgA"), []byte{1})
	assert(false, "Порядок загрузки сохранён")
	write(t, path("C_DrdProt04.TgA"), []byte{4})
	assert(true, "на паузе")
	png := filepath.Join(dir, "textures", "C_DrdProt02.png")
	write(t, png, pixel)
	assert(false, "Порядок")
	check(t, os.Remove(png))
	for i := 1; i <= 4; i++ {
		write(t, path(fmt.Sprintf("C_DrdProt0%d.TPC", i)), pixel)
		assert(false, "Порядок")
	}
}

func TestProtocolCustomPackagePreserved(t *testing.T) {
	root := t.TempDir()
	addHeadFixture(t, root, protocolID, "unrelated.tga")
	packs := []Pack{{CharactersID, "User/Characters"}}
	for i := 1; i <= 4; i++ {
		write(t, filepath.Join(root, packs[0].Path, "Override", fmt.Sprintf("c_drdprot0%d.tga", i)), pixel)
	}
	layers, err := LayersWithPacks(root, true, StockOptions{}, packs)
	check(t, err)
	report, err := OverlapReport(context.Background(), root, true, packs)
	check(t, err)
	if !strings.Contains(layers, protocolID) || strings.Contains(report, "Protocol Droid HD") {
		t.Fatalf("treated custom add-on as a known release: %s %s", layers, report)
	}
}
