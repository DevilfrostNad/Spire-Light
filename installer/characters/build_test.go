package characters

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func write(t *testing.T, p string, data []byte) {
	t.Helper()
	must(t, os.MkdirAll(filepath.Dir(p), 0700))
	must(t, os.WriteFile(p, data, 0600))
}

func read(t *testing.T, p string) []byte {
	t.Helper()
	b, err := os.ReadFile(p)
	must(t, err)
	return b
}

// Artificial headers only. No game files are used by these tests.
func model() []byte {
	head := make([]byte, 320)
	binary.LittleEndian.PutUint32(head[4:], 308)
	binary.LittleEndian.PutUint32(head[8:], 4)
	binary.LittleEndian.PutUint32(head[12:], 4273776)
	binary.LittleEndian.PutUint32(head[52:], 196)
	return head
}

func tga() []byte {
	header := make([]byte, 21)
	header[2], header[12], header[14], header[16] = 2, 1, 1, 24
	return header
}

func tpc() []byte {
	header := make([]byte, 132)
	header[8], header[10], header[12], header[13] = 1, 1, 4, 1
	return header
}

func archive(t *testing.T, p string, files map[string][]byte) {
	t.Helper()
	var data bytes.Buffer
	z := zip.NewWriter(&data)
	for name, body := range files {
		f, err := z.Create(name)
		must(t, err)
		_, err = f.Write(body)
		must(t, err)
	}
	must(t, z.Close())
	write(t, p, data.Bytes())
}

func TestCombined(t *testing.T) {
	root := filepath.Join(t.TempDir(), "Мои исходники")
	src := map[string]string{}
	for _, s := range Sources {
		src[s.Key] = filepath.Join(root, s.Key)
	}
	src["jc"] += ".ZIP"
	archive(t, src["jc"], map[string][]byte{
		"JC/Override/n_repsold.mdl": model(), "JC/Override/N_RepSold.MDX": []byte("male"),
		"JC/Override/n_repsold_f.mdl": model(), "JC/Override/n_repsold_f.mdx": []byte("body"),
		"JC/Override/N_REPSOLD_F01.TPC": tpc(), "JC/Optional Player Clothing/n_repsold.mdl": []byte("skip"),
		"JC/Override/appearance.2da": []byte("skip"),
	})
	add := func(key, name string, body []byte) {
		dir := "Override"
		if key == "trask" {
			dir = "tslpatchdata"
		}
		write(t, filepath.Join(src[key], dir, name), body)
	}
	for key, models := range map[string][]string{
		"redrob": {"n_repsold_f", "p_carthh", "pmha01", "pmbbm"},
		"carth":  {"p_carthh"},
		"party":  {"p_carthh", "p_carthbb", "p_bastilah", "p_bastilabb"},
		"dorak":  {"n_dorakh"},
		"trask":  {"n_traskh", "p_carthh"},
	} {
		for _, name := range models {
			add(key, name+".mdl", model())
			add(key, name+".mdx", []byte(key[:4]))
		}
	}
	add("carth", "p_carthh01.tga", tga())
	add("party", "p_bastilah04.tga", tga())
	add("party", "p_carthh01.tpc", tpc())
	add("redrob", "p_carthh01.tpc", tpc())
	add("redrob", "p_carthh01.txi", []byte("mipmap 1"))
	add("redrob", "n_traskh.tga", tga())
	add("redrob", "n_repsold_f01.tga", tga())
	add("redrob", "pmha01d1.tga", tga())
	add("redrob", "pmha01.tga", tga())
	add("redrob", "pmha01.txi", []byte("mipmap 1"))
	add("redrob", "pmha01.ncs", []byte("ignored"))
	add("redrob", "pmbbm01.tpc", tpc())
	add("redrob", "tslpatchdata/n_traskh.mdl", []byte("skip"))
	add("trask", "changes.ini", []byte("skip"))
	add("trask", "setup.exe", []byte("skip"))
	add("citizens", "n_selkath01.tpc", tpc())
	add("gear", "p_hk47_01.tga", tga())
	out := filepath.Join(t.TempDir(), "pack")
	var events []string
	must(t, Build(src, out, func(msg string) { events = append(events, msg) }))
	if len(events) < len(src) {
		t.Fatal(events)
	}
	report := read(t, filepath.Join(out, "spire-manifest.json"))
	if bytes.Contains(report, []byte("Мои исходники")) {
		t.Fatal("local path in manifest")
	}
	var m manifest
	must(t, json.Unmarshal(report, &m))
	if m.Schema != 1 || m.Version != "0.8.0" || m.Game != "k1" || len(m.Sources) != len(Sources) {
		t.Fatalf("unexpected metadata %s", report)
	}
	credits := string(read(t, filepath.Join(out, "CREDITS.txt")))
	for _, source := range Sources {
		if !strings.Contains(credits, source.URL) || !strings.Contains(credits, source.Author) {
			t.Fatal(source)
		}
	}
	if !strings.Contains(credits, "CC BY-NC 4.0") || string(read(t, filepath.Join(out, "mod.toml"))) != modTOML {
		t.Fatal("credits or mod.toml")
	}
	chosen := map[string]string{}
	for _, f := range m.Files {
		body := read(t, filepath.Join(out, "Override", f.Name))
		sum := sha256.Sum256(body)
		if f.SHA256 != hex.EncodeToString(sum[:]) || f.Size != int64(len(body)) {
			t.Fatal(f)
		}
		chosen[f.Name] = f.Source
	}
	if len(chosen) != 29 || chosen["n_selkath01.tpc"] != "citizens" || chosen["p_hk47_01.tga"] != "gear" ||
		chosen["n_repsold_f01.tpc"] != "jc" || chosen["p_carthh01.tga"] != "carth" ||
		chosen["n_traskh.mdl"] != "trask" || chosen["pmha01d1.tga"] != "redrob" ||
		chosen["p_carthbb.mdx"] != "party" || chosen["n_dorakh.mdl"] != "dorak" {
		t.Fatal(chosen)
	}
	for _, s := range []string{"p_carthh01.tpc", "p_carthh01.txi", "pmha01.ncs", "n_repsold_f01.tga", "n_traskh.tga", "setup.exe", "appearance.2da"} {
		if chosen[s] != "" {
			t.Fatal(s)
		}
	}
	won := map[string]string{}
	for _, d := range m.Decisions {
		if len(d.Excluded) > 0 {
			won[d.Family] = d.Winner
		}
	}
	if !reflect.DeepEqual(won, map[string]string{"carth_head": "carth", "uniform": "jc", "trask": "trask"}) {
		t.Fatal(won)
	}
	if string(read(t, filepath.Join(out, "Override", "p_carthh.mdx"))) != "cart" {
		t.Fatal("wrong model")
	}
	again := out + "2"
	must(t, Build(src, again, nil))
	if !bytes.Equal(report, read(t, filepath.Join(again, "spire-manifest.json"))) {
		t.Fatal("manifest is not deterministic")
	}
}

func reject(t *testing.T, inputs map[string]string, out, reason string) {
	t.Helper()
	err := Build(inputs, out, nil)
	if err == nil || !strings.Contains(err.Error(), reason) {
		t.Fatalf("expected %q, got %v", reason, err)
	}
	if _, err := os.Lstat(out); !os.IsNotExist(err) {
		t.Fatal("published partial output")
	}
	siblings, err := os.ReadDir(filepath.Dir(out))
	must(t, err)
	for _, s := range siblings {
		if strings.HasPrefix(s.Name(), ".spire-characters-") {
			t.Fatal("staging files left behind")
		}
	}
}

func TestInvalidInputs(t *testing.T) {
	k2 := model()
	binary.LittleEndian.PutUint32(k2[12:], 4285200)
	badRoot := model()
	binary.LittleEndian.PutUint32(badRoot[52:], 23)
	badLength := model()
	binary.LittleEndian.PutUint32(badLength[4:], 256)
	for _, tc := range []struct {
		label, key, want string
		files            map[string][]byte
	}{
		{"duplicate", "redrob", "Несколько", map[string][]byte{"pmha01.tga": tga(), "Other/PMHA01.TGA": tga()}},
		{"orphan", "redrob", "TXI", map[string][]byte{"pmha01.txi": []byte("mipmap")}},
		{"two formats", "redrob", "TGA", map[string][]byte{"pmha01.tpc": tpc(), "pmha01.tga": tga()}},
		{"missing model", "carth", "MDL", map[string][]byte{"P_CarthH.mdx": []byte("test")}},
		{"different folders", "trask", "MDX", map[string][]byte{"a/n_traskh.mdl": model(), "b/n_traskh.mdx": []byte("test")}},
		{"missing party texture", "party", "P_BastilaH04", map[string][]byte{"p_bastilah.mdl": model(), "p_bastilah.mdx": []byte("test")}},
		{"k2", "trask", "KOTOR II", map[string][]byte{"n_traskh.mdl": k2, "n_traskh.mdx": []byte("test")}},
		{"invalid root", "trask", "повреждён", map[string][]byte{"n_traskh.mdl": badRoot, "n_traskh.mdx": []byte("test")}},
		{"invalid length", "trask", "повреждён", map[string][]byte{"n_traskh.mdl": badLength, "n_traskh.mdx": []byte("test")}},
		{"missing bytes", "trask", "Размер MDX", map[string][]byte{"n_traskh.mdl": model(), "n_traskh.mdx": []byte("a")}},
		{"short TPC", "redrob", "повреждён", map[string][]byte{"pmha01.tpc": tpc()[:131]}},
		{"short TGA", "redrob", "повреждён", map[string][]byte{"pmha01.tga": tga()[:20]}},
		{"wrong file", "redrob", "повреждён", map[string][]byte{"pmha01.tga": tga(), "pmha01.txi": []byte("MZstuff")}},
		{"empty", "redrob", "Пустой", map[string][]byte{"pmha01.tga": nil}},
		{"not supported", "redrob", "Нет поддерживаемых", map[string][]byte{"pmha01.ncs": []byte("a"), "TSL/pmha01.tga": tga()}},
	} {
		t.Run(tc.label, func(t *testing.T) {
			root := t.TempDir()
			in := filepath.Join(root, "input.zip")
			archive(t, in, tc.files)
			reject(t, map[string]string{tc.key: in}, filepath.Join(root, "out"), tc.want)
		})
	}
}

func TestHostileNames(t *testing.T) {
	root := t.TempDir()
	in := filepath.Join(root, "input.zip")
	out := filepath.Join(root, "out")
	for _, name := range []string{"../escape", "..\\escape", "a/../../escape", "/absolute", "D:/path", "a\x00b", "a:b"} {
		archive(t, in, map[string][]byte{"pmha01.tga": tga(), name: []byte("x")})
		reject(t, map[string]string{"redrob": in}, out, "ZIP")
	}
	var b bytes.Buffer
	writer := zip.NewWriter(&b)
	h := &zip.FileHeader{Name: "pmha01.tga"}
	h.SetMode(os.ModeSymlink | 0777)
	f, err := writer.CreateHeader(h)
	must(t, err)
	_, err = f.Write([]byte("other"))
	must(t, err)
	must(t, writer.Close())
	write(t, in, b.Bytes())
	reject(t, map[string]string{"redrob": in}, out, "ZIP")
}

func TestOutputProtection(t *testing.T) {
	root := t.TempDir()
	in := filepath.Join(root, "source")
	out := filepath.Join(root, "output")
	write(t, filepath.Join(in, "pmha01.tga"), tga())
	inputs := map[string]string{"redrob": in}
	reject(t, inputs, filepath.Join(in, "inside"), "вне")
	reject(t, nil, out, "хотя бы")
	reject(t, map[string]string{"invalid": in}, out, "Неизвестный")
	write(t, filepath.Join(out, "keep"), []byte("unchanged"))
	if Build(inputs, out, nil) == nil || string(read(t, filepath.Join(out, "keep"))) != "unchanged" {
		t.Fatal("clobbered output")
	}
}

func TestNoFallbackForBrokenWinner(t *testing.T) {
	root := t.TempDir()
	redrob := filepath.Join(root, "redrob")
	carth := filepath.Join(root, "carth")
	write(t, filepath.Join(redrob, "p_carthh01.tga"), tga())
	write(t, filepath.Join(carth, "p_carthh.mdl"), model())
	reject(t, map[string]string{"redrob": redrob, "carth": carth}, filepath.Join(root, "pack"), "MDX")
}

func TestFolderSymlink(t *testing.T) {
	root := t.TempDir()
	in := filepath.Join(root, "source")
	write(t, filepath.Join(in, "pmha01.tga"), tga())
	if err := os.Symlink(filepath.Join(in, "pmha01.tga"), filepath.Join(in, "copy")); err != nil {
		t.Skipf("symlinks unavailable %v", err)
	}
	reject(t, map[string]string{"redrob": in}, filepath.Join(root, "pack"), "ссыл")
}

func TestOversizeAndCRC(t *testing.T) {
	root := t.TempDir()
	in := filepath.Join(root, "source.zip")
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	item, err := z.CreateHeader(&zip.FileHeader{Name: "pmha01.tga", Method: zip.Store})
	must(t, err)
	_, err = item.Write(tga())
	must(t, err)
	must(t, z.Close())
	data := b.Bytes()
	idx := bytes.Index(data, tga())
	if idx < 0 {
		t.Fatal("fixture texture missing")
	}
	data[idx+20] ^= 1
	write(t, in, data)
	reject(t, map[string]string{"redrob": in}, filepath.Join(root, "out"), "checksum")
	for _, size := range []uint64{maxFile + 1, ^uint64(0)} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			inv := inventory{}
			if inv.add("redrob", "pmha01.tga", size, false, nil) == nil {
				t.Fatal("accepted oversized resource")
			}
		})
	}
}

func TestCompressedTextureMips(t *testing.T) {
	// 4x4, 2x2 and 1x1 compressed levels each occupy a single DXT block.
	for _, blockSize := range []int{8, 16} {
		h := make([]byte, 128)
		h[0], h[8], h[10], h[12], h[13] = byte(blockSize), 4, 4, byte(blockSize/4), 3
		size := int64(128 + blockSize*3)
		name := "pmha01.tpc"
		files := entries{name: &entry{size: size}}
		must(t, checkHeader(name, h, files))
		files[name].size--
		if checkHeader(name, h, files) == nil {
			t.Fatal("truncated mip accepted")
		}
		files[name].size = size
		h[0]--
		if checkHeader(name, h, files) == nil {
			t.Fatal("invalid compressed block accepted")
		}
	}
}

func TestOnlyExpectedResources(t *testing.T) {
	for name, expect := range map[string]string{
		"pmbbm01.tpc": "player_cloth", "pfbbs.tga": "player_cloth", "pfhb05d2.tga": "player_head",
		"pmha01d.txi": "player_head", "n_repsold_fh.mdl": "soldier_head", "n_repsold01_n.tpc": "uniform",
		"pmha01d4.tga": "", "pmha06.mdl": "", "pmha01.tga.exe": "", "pmbbm01.mdl": "", "n_repsold.ncs": "",
		"pmbbm01.tga\n": "", "n_repsold01.zip": "", "pmha01.mdl.zip": "", "pmbbm01.nss": "", "appearance.2da": "",
	} {
		if got := classify("redrob", "override", name); got != expect {
			t.Errorf("%s matched %q instead of %q", name, got, expect)
		}
	}
	for _, parent := range []string{"__macosx", "backup", "tslpatchdata", "my/reference normals", "kotor2", "folder/.hidden"} {
		if classify("redrob", parent, "pmha01.tga") != "" {
			t.Fatal(parent)
		}
	}
}

func TestCharacterSourceFolders(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "Faces v2.zip")
	k1 := tga()
	k1[18] = 123 // Distinguish the pixel from its K2 namesake.
	archive(t, src, map[string][]byte{
		"KOTOR I/Override/PMHA01.tga":  k1,
		"KOTOR II/Override/pmha01.tga": tga(),
		"Backup 2025/PFHB05D2.tga":     tga(),
		"TSL only/PMBBM01.tpc":         tpc(),
	})
	trask := filepath.Join(root, "K1CP", "TSLPatcher", "tslpatchdata")
	write(t, filepath.Join(trask, "N_TraskH.mdl"), model())
	write(t, filepath.Join(trask, "N_TraskH.mdx"), []byte("mesh"))
	out := filepath.Join(root, "out")
	must(t, Build(map[string]string{"redrob": src, "trask": filepath.Join(root, "K1CP")}, out, nil))
	files, err := os.ReadDir(filepath.Join(out, "Override"))
	must(t, err)
	var names []string
	for _, file := range files {
		names = append(names, file.Name())
	}
	if !reflect.DeepEqual(names, []string{"n_traskh.mdl", "n_traskh.mdx", "pmha01.tga"}) {
		t.Fatal(names)
	}
	if !bytes.Equal(read(t, filepath.Join(out, "Override", "pmha01.tga")), k1) {
		t.Fatal("wrong head texture")
	}
}

func TestCharacterSourceRoot(t *testing.T) {
	for _, folder := range []string{"KOTOR II", "Backup 2025", "Reference Normals", "Optional Player Clothing"} {
		t.Run(folder, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, folder)
			write(t, filepath.Join(dir, "PMHA01.tga"), tga())
			reject(t, map[string]string{"redrob": dir}, filepath.Join(root, "out"), "KOTOR I")
		})
	}
	t.Run("ZIP", func(t *testing.T) {
		root := t.TempDir()
		src := filepath.Join(root, "Faces (TSL).ZIP")
		archive(t, src, map[string][]byte{"Override/PMHA01.tga": tga()})
		reject(t, map[string]string{"redrob": src}, filepath.Join(root, "out"), "KOTOR I")
	})
}

func TestDirectOverrideSelection(t *testing.T) {
	root := t.TempDir()
	collection := filepath.Join(root, "Архив KOTOR II и KOTOR I")
	out := filepath.Join(root, "out")
	makeOverride := func(label string) string {
		dir := filepath.Join(collection, label, "oVeRRide")
		write(t, filepath.Join(dir, "pmha01.tga"), tga())
		write(t, filepath.Join(dir, "w_blstrpstl_003.tga"), tga())
		return dir
	}
	for _, folder := range []string{"KOTOR II", "KotOR   2", "swkotor2", "The Sith Lords", "Backup 2025"} {
		dir := makeOverride(folder)
		for _, key := range []string{"redrob", "gear"} {
			reject(t, map[string]string{key: dir}, out, "KOTOR I")
		}
	}
	k1 := makeOverride("KOTOR I")
	patch := filepath.Join(collection, "tslpatchdata", "Override")
	write(t, filepath.Join(patch, "n_traskh.mdl"), model())
	write(t, filepath.Join(patch, "n_traskh.mdx"), []byte("mesh"))
	must(t, Build(map[string]string{"redrob": k1, "gear": k1, "trask": patch}, out, nil))
	for _, name := range []string{"pmha01.tga", "w_blstrpstl_003.tga", "n_traskh.mdl"} {
		read(t, filepath.Join(out, "Override", name))
	}
}
