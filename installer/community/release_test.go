package community

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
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

type roundTrip func(*http.Request) *http.Response

func (rt roundTrip) RoundTrip(req *http.Request) (*http.Response, error) {
	if err := req.Context().Err(); err != nil {
		return nil, err
	}
	return rt(req), nil
}

func reply(code int, body []byte) *http.Response {
	return &http.Response{StatusCode: code, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(body)), ContentLength: int64(len(body))}
}

func manifest(owner, tag string, assets ...asset) []byte {
	off := false
	l := listing{Tag: tag, Page: "https://github.com/" + owner + "/releases/tag/" + tag, Draft: &off, Prerelease: &off, Assets: append([]asset{}, assets...)}
	b, _ := json.Marshal(l)
	return b
}

func example(owner, tag, file string, b []byte) asset {
	return asset{Name: file, State: "uploaded", Address: "https://github.com/" + owner + "/releases/download/" + tag + "/" + file, Size: int64(len(b)), Digest: fmt.Sprintf("sha256:%x", sha256.Sum256(b))}
}

func TestPinned(t *testing.T) {
	a := example(jcRepo, "v1.4.0", "KOTOR1-Republic-Soldier_v1.4.0.zip", nil)
	a.Size = 2103921
	a.Digest = "sha256:8e38d79359888df01160929815dc8d87e82a6997ff1f79ea7f8615484581717e"
	calls := 0
	get := roundTrip(func(req *http.Request) *http.Response {
		calls++
		if req.URL.String() != "https://api.github.com/repos/JCarter426/KOTOR1-Republic-Soldier/releases/latest" || req.Method != "GET" || req.Header.Get("Authorization") != "" {
			t.Fatal(req)
		}
		return reply(200, manifest(jcRepo, "v1.4.0", a))
	})
	r, err := check(context.Background(), "jc", get)
	if err != nil || calls != 1 || r.Size != a.Size || r.SHA256 != jcSHA || r.Version != "1.4.0" || !r.valid() {
		t.Fatal(r, err)
	}
	for _, change := range []func(*asset){
		func(a *asset) { a.Size++ }, func(a *asset) { a.Digest = "sha256:" + strings.Repeat("b", 64) },
		func(a *asset) { a.Name = "KOTOR1-Republic-Soldier_v1.4.1.zip" },
	} {
		old := a
		change(&a)
		if _, err := check(context.Background(), "jc", get); err == nil {
			t.Fatal(a)
		}
		a = old
	}
	for _, v := range []string{"1.3.9", "1.4.1", "2.0.0"} {
		a = example(jcRepo, "v"+v, "KOTOR1-Republic-Soldier_v"+v+".zip", []byte("synthetic"))
		m, err := parse(manifest(jcRepo, "v"+v, a), jcRepo)
		if v == "1.3.9" {
			if err == nil {
				t.Fatal("rollback accepted")
			}
		} else if err != nil || m["jc"].Version != v {
			t.Fatal(v, err)
		}
	}
}

func TestSupplements(t *testing.T) {
	h := example(spireRepo, "v1.2.0", "sl-hills-1.0.0.zip", []byte("h"))
	p := example(spireRepo, "v1.2.0", "sl-panels-2.0.9.zip", []byte("p"))
	m := manifest(spireRepo, "v1.2.0", h, p, asset{Name: "setup.exe"})
	calls := 0
	client := roundTrip(func(req *http.Request) *http.Response {
		calls++
		if req.URL.String() != "https://api.github.com/repos/DevilfrostNad/Spire-Light/releases/latest" {
			t.Fatal(req.URL)
		}
		return reply(200, m)
	})
	set, err := latest(context.Background(), spireRepo, client)
	if err != nil || calls != 1 || len(set) != 2 || set["hills"].Version != "1.0.0" || set["panels"].Version != "2.0.9" {
		t.Fatal(set, err)
	}
	m = manifest(spireRepo, "v1.2.0")
	if r, err := latest(context.Background(), spireRepo, client); err != nil || len(r) != 0 {
		t.Fatal("unpublished", r, err)
	}
	if _, err := check(context.Background(), "hills", client); err == nil {
		t.Fatal("empty release")
	}
	if _, err := Check(context.Background(), "unknown"); err == nil {
		t.Fatal("unexpected key")
	}
	for _, bad := range [][]byte{
		nil, append(m, '!'), manifest(spireRepo, "v1.2.0", p, p), manifest(spireRepo, "v1.2.0-beta", h),
		manifest(spireRepo, "v1.2.0", example(spireRepo, "v1.2.0", "sl-hills-1.0.0-beta.zip", []byte("xx"))),
		manifest(jcRepo, "v1.2.0", h), bytes.Replace(m, []byte("false"), []byte("true"), 1),
		bytes.ReplaceAll(m, []byte("false"), []byte("null")), bytes.Repeat([]byte("x"), maxJSON+1),
	} {
		m = bad
		if _, err := latest(context.Background(), spireRepo, client); err == nil {
			t.Fatal("invalid listing accepted")
		}
	}
	for _, change := range []func(*asset){
		func(a *asset) { a.Address = "http" + a.Address[5:] },
		func(a *asset) { a.Address += "?x" },
		func(a *asset) { a.Address = strings.Replace(a.Address, spireRepo, "someone/Spire-Light", 1) },
		func(a *asset) { a.Address = strings.Replace(a.Address, "v1.2.0", "v1.2.1", 1) },
		func(a *asset) { a.Address = p.Address }, func(a *asset) { a.Digest = "sha256:invalid" },
		func(a *asset) { a.Size = 0 }, func(a *asset) { a.Size = maxArchive + 1 }, func(a *asset) { a.State = "new" },
	} {
		invalid := h
		change(&invalid)
		if _, err := parse(manifest(spireRepo, "v1.2.0", invalid), spireRepo); err == nil {
			t.Fatal(invalid)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Supplements(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func archive(t *testing.T) []byte {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	w, err := z.Create("example.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = w.Write([]byte("synthetic ZIP")); err != nil {
		t.Fatal(err)
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func checked(t *testing.T, data []byte) Release {
	a := example(spireRepo, "v1.8.0", "sl-hills-1.0.0.zip", data)
	s, err := parse(manifest(spireRepo, "v1.8.0", a), spireRepo)
	if err != nil {
		t.Fatal(err)
	}
	return s["hills"]
}

func redirectTo(url string) *http.Response {
	r := reply(302, nil)
	r.Header.Set("Location", url)
	return r
}

func TestDownload(t *testing.T) {
	data := archive(t)
	r := checked(t, data)
	dir := t.TempDir()
	const cdn = "https://release-assets.githubusercontent.com/private?sig=example"
	get := roundTrip(func(req *http.Request) *http.Response {
		switch req.URL.String() {
		case r.checked.Address:
			return redirectTo(cdn)
		case cdn:
			return reply(200, data)
		}
		t.Fatal(req.URL)
		return nil
	})
	last := -1
	path, err := download(context.Background(), r, dir, func(p int, msg string) {
		if p <= last || p > 100 || msg == "" {
			t.Error(p, msg)
		}
		last = p
	}, get)
	if err != nil || path != filepath.Join(dir, r.checked.Name) || last != 100 {
		t.Fatal(path, err, last)
	}
	if _, err := download(context.Background(), r, dir, nil, get); err == nil {
		t.Fatal("overwritten")
	}
	if b, e := os.ReadFile(path); e != nil || !bytes.Equal(b, data) {
		t.Fatal(e)
	}
}

func TestDownloadFailure(t *testing.T) {
	data := archive(t)
	corrupt := bytes.Clone(data)
	corrupt[12] ^= 1
	r := checked(t, data)
	dir := t.TempDir()
	for _, bad := range []*http.Response{reply(404, nil), reply(200, []byte("invalid size")), reply(200, corrupt), reply(200, append(data, '!')), reply(200, data[:9])} {
		if bad.ContentLength == 9 || bad.ContentLength > int64(len(data)) {
			bad.ContentLength = -1
		}
		if _, err := download(context.Background(), r, dir, nil, roundTrip(func(*http.Request) *http.Response { return bad })); err == nil {
			t.Fatal("bad download")
		}
	}
	for _, url := range []string{"http://release-assets.githubusercontent.com/", "https://objects.githubusercontent.com.evil.invalid/", "https://github.com/other", "https://u@objects.githubusercontent.com/", "https://objects.githubusercontent.com:443/"} {
		n := 0
		_, err := download(context.Background(), r, dir, nil, roundTrip(func(*http.Request) *http.Response { n++; return redirectTo(url) }))
		if n != 1 || err == nil {
			t.Fatal(url, n, err)
		}
	}
	html := []byte("<html>login</html>")
	if _, err := download(context.Background(), checked(t, html), dir, nil, roundTrip(func(*http.Request) *http.Response { return reply(200, html) })); err == nil {
		t.Fatal("HTML accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, err := download(ctx, r, dir, func(p int, _ string) {
		if p > 0 {
			cancel()
		}
	}, roundTrip(func(*http.Request) *http.Response { return reply(200, data) }))
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatal("partial output", files, err)
	}
	for _, change := range []func(*Release){func(s *Release) { s.Key = "panels" }, func(s *Release) { s.Version = "2.0.0" }, func(s *Release) { s.Size++ }, func(s *Release) { s.SHA256 = jcSHA }} {
		altered := r
		change(&altered)
		if _, err := Download(context.Background(), altered, dir, nil); !errors.Is(err, invalid) {
			t.Fatal(err)
		}
	}
}
