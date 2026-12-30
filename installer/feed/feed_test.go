package feed

import (
	"bytes"
	"context"
	"crypto/sha256"
	"debug/pe"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (fn roundTrip) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }

func response(data []byte) *http.Response {
	return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(data)), ContentLength: int64(len(data)), Header: make(http.Header)}
}

// A synthetic header, never run. No Windows binaries or network needed.
func image(machine uint16) []byte {
	data := make([]byte, 350000)
	copy(data, "MZ")
	data[0x3c] = 128
	copy(data[128:], "PE")
	h := data[132:]
	put := binary.LittleEndian.PutUint16
	put(h, machine)
	put(h[2:], 1)
	put(h[16:], 240)
	put(h[18:], pe.IMAGE_FILE_EXECUTABLE_IMAGE)
	put(h[20:], 0x20b)
	put(h[20+16:], 0x1000)
	put(h[20+68:], pe.IMAGE_SUBSYSTEM_WINDOWS_GUI)
	put(h[20+108:], 16)
	return data
}

func metadata(b []byte, body string) []byte {
	name := "Spire-Light-Setup-1.10.0-x64.exe"
	a := map[string]any{"name": name, "state": "uploaded", "size": len(b), "digest": fmt.Sprintf("sha256:%x", sha256.Sum256(b)), "browser_download_url": downloadURL("v1.10.0", name)}
	d, _ := json.Marshal(map[string]any{"tag_name": "v1.10.0", "draft": false, "prerelease": false, "assets": []any{a}, "body": body})
	return d
}

func TestRelease(t *testing.T) {
	body := "Notes\r\n<!-- spire-light-components: {\"launcher\":\"1.10.0\",\"kjk\":\"0.26.1\",\"haze\":\"0.4.0\"} -->\r\n"
	src := metadata([]byte("test"), body)
	meta := roundTrip(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() != "https://api.github.com/repos/"+spire+"/releases/latest" || req.Header.Get("Authorization") != "" || req.Method != "GET" {
			t.Fatal(req)
		}
		return response(src), nil
	})
	r, err := latest(context.Background(), spire, "v1.9.9", meta)
	if err != nil || !r.Newer || r.Components["kjk"] != "0.26.1" || r.Tag != "v1.10.0" || r.Version != "1.10.0" || r.Size != 4 || !r.approved() {
		t.Fatal(r, err)
	}
	for _, value := range []string{"1.10.0", "1.10.1", "v2.0.0"} {
		same, err := parse(src, spire, value)
		if err != nil || same.Newer || same.approved() {
			t.Fatal(value, same, err)
		}
		same.Newer = true
		if _, err := Download(context.Background(), same, nil); !errors.Is(err, errAsset) {
			t.Fatal(err)
		}
	}
	other, err := parse([]byte(`{"tag_name":"v0.26.1","draft":false,"prerelease":false}`), kjk, "0.25.0")
	if err != nil || !other.Newer || other.URL != "https://github.com/kjk-engine/kjk/releases/tag/v0.26.1" {
		t.Fatal(other, err)
	}
	if _, err := Download(context.Background(), other, nil); !errors.Is(err, errAsset) {
		t.Fatal(err)
	}
	r.SHA256 = strings.Repeat("0", 64)
	if _, err := Download(context.Background(), r, nil); !errors.Is(err, errAsset) {
		t.Fatal(err)
	}
	for _, note := range []string{"old notes", body + body, marker + ` {"kjk":"1.0.0-rc"} -->`, marker + ` {"../bad":"1.0.0"} -->`} {
		old, err := parse(metadata([]byte("test"), note), spire, "1.0.0")
		if err != nil || old.Components != nil {
			t.Fatal(old, err)
		}
	}
}

func TestRejectInvalidMetadata(t *testing.T) {
	src := string(metadata([]byte("test"), ""))
	for _, p := range [][2]string{
		{`"draft":false`, `"draft":true`}, {`"prerelease":false`, `"prerelease":true`}, {"uploaded", "new"}, {"1.10.0", "1.10.0-rc"},
		{"v1.10.0", "v1.010.0"}, {"Spire-Light-Setup", "Spire-Light-Other"}, {"sha256:", "sha1:"}, {"sha256:", "sha256:x"},
		{`"size":4`, `"size":0`}, {`"size":4`, `"size":99999999999`}, {"github.com", "github.com.invalid"},
	} {
		bad := strings.ReplaceAll(src, p[0], p[1])
		if _, err := parse([]byte(bad), spire, "1.0.0"); err == nil {
			t.Error(p)
		}
	}
	if _, err := parse([]byte(src+strings.Repeat(" ", maxJSON)), spire, "1.0.0"); err == nil {
		t.Fatal("oversized JSON")
	}
	for _, code := range []int{302, 403, 502} {
		requests := 0
		_, err := latest(context.Background(), spire, "1.0.0", roundTrip(func(*http.Request) (*http.Response, error) {
			requests++
			resp := response([]byte(src))
			resp.StatusCode = code
			resp.Header.Set("Location", "https://invalid.example")
			return resp, nil
		}))
		if err == nil || requests != 1 {
			t.Fatal(code, requests, err)
		}
	}
}

func TestFetchAndVerify(t *testing.T) {
	for _, mode := range []string{"ok", "badsha", "short", "long", "cancel", "windows-arm", "badlength", "badhost", "plaintext", "partial", "malformed"} {
		t.Run(mode, func(t *testing.T) {
			temp := t.TempDir()
			for _, name := range []string{"TMP", "TEMP", "TMPDIR"} {
				t.Setenv(name, temp)
			}
			b := image(pe.IMAGE_FILE_MACHINE_AMD64)
			if mode == "windows-arm" {
				b = image(pe.IMAGE_FILE_MACHINE_ARM64)
			}
			if mode == "malformed" {
				b = make([]byte, 1024)
			}
			r, err := parse(metadata(b, ""), spire, "1.9.0")
			if err != nil {
				t.Fatal(err)
			}
			switch mode {
			case "short":
				b = b[:len(b)-1]
			case "long":
				b = append(b, 0)
			case "badsha":
				b[len(b)-1] ^= 1
			}
			const cdn = "https://release-assets.githubusercontent.com/file"
			calls := 0
			transport := roundTrip(func(req *http.Request) (*http.Response, error) {
				calls++
				if calls == 1 {
					if req.URL.String() != downloadURL(r.Tag, r.Name) {
						t.Fatal(req.URL)
					}
					target := cdn
					if mode == "badhost" {
						target = "https://release-assets.githubusercontent.com.evil.example/file"
					}
					if mode == "plaintext" {
						target = "http://objects.githubusercontent.com/file"
					}
					resp := response(nil)
					resp.StatusCode = 302
					resp.Header.Set("Location", target)
					return resp, nil
				}
				if req.URL.String() != cdn || calls != 2 {
					t.Fatal(req.URL, calls)
				}
				resp := response(b)
				resp.ContentLength = -1
				if mode == "badlength" {
					resp.ContentLength = r.Size + 1
				}
				if mode == "partial" {
					resp.StatusCode = 206
				}
				return resp, nil
			})
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			last := -1
			path, err := download(ctx, r, func(n int, msg string) {
				if n < last || n > 100 || msg == "" {
					t.Fatal(last, n, msg)
				}
				last = n
				if mode == "cancel" && n > 0 {
					cancel()
				}
			}, transport)
			if mode == "ok" {
				if err != nil || !filepath.IsAbs(path) || filepath.Base(path) != r.Name || last != 100 {
					t.Fatal(path, err, last)
				}
				if err = Verify(ctx, r, path); err != nil {
					t.Fatal(err)
				}
				b[1024] ^= 1
				if err = os.WriteFile(path, b, 0600); err != nil {
					t.Fatal(err)
				}
				if err = Verify(ctx, r, path); !errors.Is(err, errCheck) {
					t.Fatal(err)
				}
				if err = Cleanup(path); err != nil {
					t.Fatal(err)
				}
			} else if path != "" || err == nil || last == 100 {
				t.Fatal(mode, path, err)
			}
			if mode == "cancel" && !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
			if entries, err := os.ReadDir(temp); err != nil || len(entries) != 0 {
				t.Fatal(entries, err)
			}
		})
	}
}

func TestCleanupDoesNotRemoveOtherFiles(t *testing.T) {
	base, err := tempRoot()
	if err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp(base, TempPrefix)
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	other := filepath.Join(dir, "player.txt")
	setup := filepath.Join(dir, "Spire-Light-Setup-1.0.0-x64.exe")
	for _, file := range []string{setup, other} {
		if err = os.WriteFile(file, []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err = Cleanup(other); err == nil {
		t.Fatal("unsafe cleanup")
	}
	if err = Cleanup(setup); err == nil {
		t.Fatal("directory was not empty")
	}
	if _, err = os.Stat(other); err != nil {
		t.Fatal(err)
	}
}
