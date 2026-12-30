package lighting

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Re-exec the test binary as a synthetic KJK. No game files, outside
// commands or network requests are needed, including on Windows.
func TestLightingProcess(t *testing.T) {
	mode := os.Getenv("SPIRE_LIGHT_TEST_PROCESS")
	if mode == "" {
		return
	}
	args := os.Args[3:]
	if os.Getenv("KJK_HOME") == "" || len(args) < 3 || args[0] != "lighting" || args[len(args)-1] != "--json" {
		os.Exit(3)
	}
	check := `"check":{"game":"k1","status":"allowed","areas":10,"matching":6,"partial":[{},{}]}`
	switch args[1] {
	case "status":
		switch mode {
		case "empty":
			fmt.Println(`{"games":[{"game":"tsl","status":"installed"},{"game":"k1","status":"missing"}]}`)
		case "broken":
			fmt.Println(`{"games":[{"game":"k1","status":"broken","path":"C:/Store/bad"}]}`)
		case "wrong":
			fmt.Println(`{"games":[{"game":"tsl","status":"installed"}]}`)
		case "error":
			fmt.Println(`{"games":[{"game":null,"status":"failed","kind":"disk_full"}]}`)
			os.Exit(1)
		default:
			fmt.Println(`{"games":[{"game":"tsl","status":"missing"},{"game":"k1","status":"installed","archive":"k1.zip","areas":10,"path":"store/k1"}]}`)
		}
	case "remove":
		if len(args) != 4 || args[2] != "k1" {
			os.Exit(3)
		}
		fmt.Println(`{"games":[{"game":"k1","status":"removed"}]}`)
	case "check", "install":
		if len(args) < 5 || filepath.Base(args[2]) != ManifestName {
			os.Exit(3)
		}
		b, err := os.ReadFile(args[2])
		if err != nil || string(b) != "sample manifest" {
			os.Exit(3)
		}
		fmt.Println(`{"progress":{"step":"check","done":9,"total":10,"area":"one"}}`)
		if args[1] == "check" {
			if len(args) != 6 || args[3] != "--game" || args[4] != "k1" {
				os.Exit(3)
			}
			if mode == "refuse" {
				fmt.Println(`{"check":{"game":"k1","status":"refused","kind":"files_differ"}}`)
				os.Exit(1)
			}
			if mode == "malformed" {
				fmt.Println("not a JSON reply")
				os.Exit(0)
			}
			if mode == "wrong" {
				fmt.Println(`{"check":{"game":"tsl","status":"allowed","areas":50,"matching":50}}`)
				os.Exit(0)
			}
			fmt.Println("{" + check + "}")
		} else {
			if len(args) != 5 || filepath.Base(args[3]) != ArchiveName || filepath.Dir(args[3]) != filepath.Dir(args[2]) {
				os.Exit(3)
			}
			if b, err := os.ReadFile(args[3]); err != nil || !bytes.Equal(b, bytes.Repeat([]byte{7}, 400000)) {
				os.Exit(3)
			}
			if mode == "failinstall" {
				fmt.Println(`{"games":[{"game":"k1","status":"failed","kind":"zip_mismatch"}]}`)
				os.Exit(1)
			}
			fmt.Println(`{"progress":{"step":"unpack","done":10,"total":10,"area":"two"}}`)
			fmt.Println(`{"games":[{"game":"k1","status":"installed","areas":10,"path":"store/k1"}],` + check + "}")
		}
	default:
		os.Exit(3)
	}
	os.Exit(0)
}

func process(mode string) Command {
	return func(ctx context.Context, args ...string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, os.Args[0], append([]string{"-test.run=^TestLightingProcess$", "--"}, args...)...)
		cmd.Env = append(os.Environ(), "SPIRE_LIGHT_TEST_PROCESS="+mode, "KJK_HOME=synthetic")
		return cmd
	}
}
func TestLocalCommands(t *testing.T) {
	for _, tc := range []struct {
		mode string
		want State
		bad  bool
	}{
		{"ok", State{Installed: true, Archive: "k1.zip", Areas: 10, Path: "store/k1"}, false},
		{"broken", State{Broken: true, Path: "C:/Store/bad"}, false},
		{"empty", State{}, false}, {"error", State{}, true}, {"wrong", State{}, true},
	} {
		got, err := Status(context.Background(), process(tc.mode))
		if (err != nil) != tc.bad || got != tc.want {
			t.Errorf("%s: %+v %v", tc.mode, got, err)
		}
	}
	if err := Remove(context.Background(), process("ok")); err != nil {
		t.Fatal(err)
	}
}

func sample() (release, map[string][]byte) {
	files := map[string][]byte{}
	makeAsset := func(name string, b []byte) asset {
		files[name] = b
		return asset{name, int64(len(b)), fmt.Sprintf("%x", sha256.Sum256(b))}
	}
	m := makeAsset(ManifestName, []byte("sample manifest"))
	a := makeAsset(ArchiveName, bytes.Repeat([]byte{7}, 400000))
	sums := makeAsset("SHA256SUMS", []byte(fmt.Sprintf("%s  %s\n%s  %s\n", m.sha, m.name, a.sha, a.name)))
	return release{sums, m, a}, files
}

type transport func(*http.Request) (*http.Response, error)

func (fn transport) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }

func TestDownload(t *testing.T) {
	for _, mode := range []string{"ok", "refuse", "wrong", "malformed", "cancel", "failinstall", "badzip", "shortzip", "badsums", "badmanifest", "redirect", "notfound"} {
		t.Run(mode, func(t *testing.T) {
			pkg, files := sample()
			switch mode {
			case "badsums":
				files[pkg.sums.name][0] ^= 1
			case "badmanifest":
				files[ManifestName][0] ^= 1
			case "badzip":
				files[ArchiveName][0] ^= 1
			case "shortzip":
				files[ArchiveName] = files[ArchiveName][:10]
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var fetched, commands []string
			var temp string
			client := &http.Client{CheckRedirect: redirect, Transport: transport(func(req *http.Request) (*http.Response, error) {
				name := strings.TrimPrefix(req.URL.String(), downloadURL)
				b, ok := files[name]
				if !ok || req.Method != "GET" {
					t.Fatal(req.URL)
				}
				fetched = append(fetched, name)
				res := &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(b)), ContentLength: -1, Header: make(http.Header)}
				if mode == "redirect" {
					res.StatusCode = 302
					res.Header.Set("Location", "https://invalid.example/other")
				}
				if mode == "notfound" {
					res.StatusCode = 404
				}
				return res, nil
			})}
			command := func(ctx context.Context, args ...string) *exec.Cmd {
				commands = append(commands, args[1])
				temp = filepath.Dir(args[2])
				return process(mode)(ctx, args...)
			}
			var last int
			report := func(pct int, text string) {
				if pct < last || pct > 100 || text == "" {
					t.Errorf("Progress %d → %d", last, pct)
				}
				last = pct
				if mode == "cancel" && pct > 25 {
					cancel()
				}
			}
			s, err := pkg.apply(ctx, command, remote(client), "Загрузка", report)
			if temp != "" {
				if _, e := os.Stat(temp); !os.IsNotExist(e) {
					t.Fatal("temporary directory left behind", temp)
				}
			}
			if mode == "ok" {
				if err != nil || !s.Installed || s.Matching != 6 || s.Partial != 2 || s.Areas != 10 || s.Archive != ArchiveName || last != 100 {
					t.Fatal(s, last, err)
				}
			} else if err == nil || s.Installed || last == 100 {
				t.Fatal(s, last, err)
			}
			if mode == "refuse" && !errors.Is(err, ErrNoMatch) {
				t.Fatal(err)
			}
			if mode == "cancel" && !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
			wantSteps := map[string]int{"ok": 2, "failinstall": 2, "badzip": 1, "shortzip": 1, "cancel": 1, "wrong": 1, "refuse": 1, "malformed": 1}
			if len(commands) != wantSteps[mode] {
				t.Fatal(mode, commands, err)
			}
			switch mode {
			case "ok", "badzip", "shortzip", "cancel", "failinstall":
				if strings.Join(fetched, ",") != "SHA256SUMS,"+ManifestName+","+ArchiveName {
					t.Fatal(fetched)
				}
			default:
				if len(fetched) > 2 {
					t.Fatal("ZIP was requested before KJK approval", fetched)
				}
			}
		})
	}
}

func TestImport(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Новая папка")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	pkg, files := sample()
	for name, b := range files {
		if err := os.WriteFile(filepath.Join(dir, name), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	s, err := pkg.apply(context.Background(), process("ok"), local(dir), "Импорт", nil)
	if err != nil || !s.Installed {
		t.Fatal(s, err)
	}
	for name, b := range files {
		if after, e := os.ReadFile(filepath.Join(dir, name)); e != nil || !bytes.Equal(b, after) {
			t.Fatal(name, e)
		}
	}
	if _, err = Import(context.Background(), process("ok"), dir, nil); err == nil {
		t.Fatal("accepted unofficial files")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = Install(ctx, process("ok"), nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
