package translation

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// All HTML, responses and ZIPs below are synthetic. No network is used.
const key = "https://disk.yandex.ru/d/new-Source_123"
const page = `<a href="https://disk.yandex.ru/d/otherPatch123">Other patch</a>
<p class="title">Скачать</p><ul class="buttons"><li>
<a href="` + key + `"><span>Яндекс Диск</span></a>
</li></ul>
<dt>Версия русификатора:</dt><dd class="version">1.0 от 25.12.2026</dd>
<dt>Требуемая версия игры:</dt><dd>2.0</dd>
<script>"\u003Cstrong>Версия 1.0 от 25.12.2026\u003C/strong>"
"\u003Cstrong>Версия 1.1 от 28.12.2026\u003C/strong>"
"\u003Cstrong>Версия 0.9 от 12.11.2026\u003C/strong>"</script>`
const signed = "https://downloader.disk.yandex.ru/disk/mock?sign=SECRET"
const storage = "https://s123.storage.yandex.net/disk/mock?sign=SECRET"

func metadata(name, hash string, size int64) string {
	return fmt.Sprintf(`{"name":%q,"type":"file","sha256":%q,"size":%d}`, name, hash, size)
}

type transport func(*http.Request) (*http.Response, error)

func (fn transport) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }
func reply(body string) *http.Response {
	return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), ContentLength: int64(len(body))}
}
func redirect(address string) *http.Response {
	res := reply("")
	res.StatusCode = 302
	res.Header.Set("Location", address)
	return res
}
func api(t *testing.T, html, info string) service {
	t.Helper()
	return service{transport: transport(func(req *http.Request) (*http.Response, error) {
		if req.Method != "GET" || req.Body != nil {
			t.Fatalf("unexpected method %q", req.Method)
		}
		switch req.URL.String() {
		case pageURL:
			return reply(html), nil
		case resourceURL + "?public_key=" + url.QueryEscape(key):
			return reply(info), nil
		}
		t.Fatalf("unexpected request %q", req.URL)
		return nil, nil
	})}
}
func TestAuthorMetadata(t *testing.T) {
	raw := metadata(fileName, originalSHA, originalSize)
	r, err := api(t, page, raw).check(context.Background())
	if err != nil || r.Version != "1.0" || r.Changelog != "1.1" || r.key != key || r.SHA256 != originalSHA || r.Size != originalSize {
		t.Fatal(r, err)
	}
	for _, bad := range []string{
		"", "{}", page + page, strings.Replace(page, "Скачать", "other", 1),
		strings.Replace(page, key, "https://outside.invalid/d/123456789", 1),
		strings.Replace(page, key, key+"?extra", 1),
		strings.Replace(page, "</ul>", `<a href="https://disk.yandex.ru/d/differentKey"></a></ul>`, 1),
		strings.Replace(page, "1.0 от 25", "1.0-beta от 25", 1),
	} {
		if _, err := parsePage(bad); err == nil {
			t.Error("accepted invalid page")
		}
	}
	for _, bad := range []string{
		"invalid", metadata("other.zip", originalSHA, originalSize), metadata(fileName, originalSHA, originalSize+1),
		metadata(fileName, strings.Repeat("a", 64), originalSize), strings.Replace(raw, `"file"`, `"dir"`, 1),
		metadata(fileName, "", 0), metadata(fileName, "123", maxSize+1),
	} {
		if _, err := api(t, page, bad).check(context.Background()); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
	r.SHA256 = strings.Repeat("0", 64)
	if _, err := Download(context.Background(), r, t.TempDir(), nil); err == nil {
		t.Fatal("failed to enforce SHA pin")
	}
}

func payload(t *testing.T) (Release, string) {
	t.Helper()
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	w, err := writer.CreateHeader(&zip.FileHeader{Name: "sample.txt", Method: zip.Store})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = w.Write(bytes.Repeat([]byte("test"), 160000)); err != nil {
		t.Fatal(err)
	}
	if err = writer.Close(); err != nil {
		t.Fatal(err)
	}
	sha := fmt.Sprintf("%x", sha256.Sum256(buf.Bytes()))
	newer := strings.Replace(page, "1.0 от 25", "1.2 от 25", 1)
	release, err := api(t, newer, metadata(fileName, sha, int64(buf.Len()))).check(context.Background())
	if err != nil || release.Version != "1.2" {
		t.Fatal(release, err)
	}
	return release, buf.String()
}

func downloadService(t *testing.T, href string, fetch transport) service {
	t.Helper()
	return service{idle: 5 * time.Second, transport: transport(func(req *http.Request) (*http.Response, error) {
		if req.Header.Get("Referer") != "" || req.Header.Get("Cookie") != "" {
			t.Fatal("shared sensitive headers")
		}
		if req.URL.String() == resourceURL+"/download?public_key="+url.QueryEscape(key) {
			return reply(fmt.Sprintf(`{"method":"GET","href":%q,"templated":false}`, href)), nil
		}
		return fetch(req)
	})}
}
func TestSpaceBeforeDownload(t *testing.T) {
	r, data := payload(t)
	for _, tc := range []struct {
		name           string
		free           uint64
		known, blocked bool
	}{
		{"zero", 0, true, true}, {"short", uint64(r.Size) - 1, true, true},
		{"exact", uint64(r.Size), true, false}, {"large", 1 << 42, true, false},
		{"unknown", 0, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			s := downloadService(t, signed, func(*http.Request) (*http.Response, error) { return reply(data), nil })
			if tc.blocked {
				s.transport = transport(func(*http.Request) (*http.Response, error) { t.Fatal("attempted network access"); return nil, nil })
			}
			checked := 0
			s.available = func(path string) (uint64, bool) {
				if path != dir {
					t.Fatal("wrong download volume")
				}
				checked++
				return tc.free, tc.known
			}
			file, err := s.download(context.Background(), r, dir, nil)
			if checked != 1 {
				t.Fatal("space check skipped or repeated")
			}
			if tc.blocked {
				if err == nil || !strings.Contains(err.Error(), "МиБ") || file != "" {
					t.Fatal(err)
				}
				if entries, e := os.ReadDir(dir); e != nil || len(entries) != 0 {
					t.Fatal("partial ZIP")
				}
			} else if err != nil || file != filepath.Join(dir, fileName) {
				t.Fatal(err)
			}
		})
	}
}

func TestCheckedDownload(t *testing.T) {
	r, data := payload(t)
	s := downloadService(t, signed, func(req *http.Request) (*http.Response, error) {
		switch req.URL.String() {
		case signed:
			return redirect(storage), nil
		case storage:
			return reply(data), nil
		}
		t.Fatal("unexpected download destination")
		return nil, nil
	})
	dir := t.TempDir()
	last := -1
	path, err := s.download(context.Background(), r, dir, func(p int, msg string) {
		if p <= last || p > 100 || strings.Contains(msg, "SECRET") {
			t.Fatal(p, last, msg)
		}
		last = p
	})
	if err != nil || last != 100 || path != filepath.Join(dir, fileName) {
		t.Fatal(path, err, last)
	}
	// A second download must leave the existing archive alone.
	if _, err = s.download(context.Background(), r, dir, nil); err == nil {
		t.Fatal("overwrote existing file")
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != data {
		t.Fatal("archive changed", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatal("archive extracted or temporary file left")
	}
}

func failed(t *testing.T, ctx context.Context, s service, r Release, progress func(int, string)) {
	t.Helper()
	dir := t.TempDir()
	got, err := s.download(ctx, r, dir, progress)
	if err == nil || got != "" || strings.Contains(err.Error(), "SECRET") {
		t.Fatalf("unexpected result %q, %v", got, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Fatal("partial download left on disk", err)
	}
}
func TestDownloadFailures(t *testing.T) {
	r, data := payload(t)
	for _, bad := range []string{
		"http://downloader.disk.yandex.ru/disk/mock", "https://downloader.disk.yandex.ru.outside.invalid/",
		"https://outside.invalid", "https://downloader.disk.yandex.ru:444/file", "https://user@downloader.disk.yandex.ru/mock",
		"https://127.0.0.1/", "https://s1.storage.yandex.net.outside.invalid/",
	} {
		never := func(*http.Request) (*http.Response, error) { t.Fatal("unsafe request"); return nil, nil }
		failed(t, context.Background(), downloadService(t, bad, never), r, nil)
		s := downloadService(t, signed, func(req *http.Request) (*http.Response, error) {
			if req.URL.String() != signed {
				return never(req)
			}
			return redirect(bad), nil
		})
		failed(t, context.Background(), s, r, nil)
	}
	for _, mode := range []string{"wrong-size", "truncated", "long", "checksum", "not-zip", "cancel", "stalled", "error", "loop"} {
		t.Run(mode, func(t *testing.T) {
			target := r
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			body := data
			if mode == "not-zip" {
				body = "NO" + data[2:]
				target.SHA256 = fmt.Sprintf("%x", sha256.Sum256([]byte(body)))
			}
			s := downloadService(t, signed, func(req *http.Request) (*http.Response, error) {
				var res *http.Response
				switch mode {
				case "wrong-size":
					return reply("too short"), nil
				case "truncated":
					res = reply(body[:10])
				case "long":
					res = reply(body + "!")
				case "checksum":
					res = reply(body[:100] + "!" + body[101:])
				case "error":
					return nil, errors.New(signed)
				case "stalled":
					<-req.Context().Done()
					return nil, req.Context().Err()
				case "loop":
					return redirect(signed), nil
				default:
					res = reply(body)
				}
				res.ContentLength = -1
				return res, nil
			})
			if mode == "stalled" {
				s.idle = 25 * time.Millisecond
			}
			failed(t, ctx, s, target, func(p int, msg string) {
				if p == 100 {
					t.Fatal("reported success before validation")
				}
				if mode == "cancel" {
					cancel()
				}
			})
		})
	}
}
