package main

import (
	"context"
	"crypto/sha256"
	"debug/pe"
	"encoding/binary"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"spirelight/feed"
)

// Keep the real release URL and redirect checks but route every request,
// including any unexpected one, to the test server without a proxy or DNS.
type updateLoopback struct{ server *httptest.Server }

func (l updateLoopback) RoundTrip(req *http.Request) (*http.Response, error) {
	local := req.Clone(req.Context())
	local.Host = req.URL.Host
	local.URL.Scheme = "http"
	local.URL.Host = l.server.Listener.Addr().String()
	return l.server.Client().Transport.RoundTrip(local)
}

func TestUpdateAfterInterruptedTransfer(t *testing.T) {
	temp := t.TempDir()
	for _, k := range []string{"TMP", "TEMP", "TMPDIR"} {
		t.Setenv(k, temp)
	}
	putTest(t, filepath.Join(temp, "unrelated.part"), "keep")
	before := snapshotTest(t, temp)

	// Synthetic Windows GUI header only. The handoff callback never runs it.
	data := make([]byte, 8192)
	copy(data, "MZ")
	data[0x3c] = 128
	copy(data[128:], "PE")
	h := data[132:]
	put := binary.LittleEndian.PutUint16
	put(h, pe.IMAGE_FILE_MACHINE_AMD64)
	put(h[2:], 1)
	put(h[16:], 240)
	put(h[18:], pe.IMAGE_FILE_EXECUTABLE_IMAGE)
	put(h[20:], 0x20b)
	put(h[36:], 0x1000)
	put(h[88:], pe.IMAGE_SUBSYSTEM_WINDOWS_GUI)
	put(h[128:], 16)
	digest := fmt.Sprintf("%x", sha256.Sum256(data))
	const name = "Spire-Light-Setup-1.5.0-x64.exe"
	const asset = "github.com/DevilfrostNad/Spire-Light/releases/download/v1.5.0/" + name
	const cdn = "release-assets.githubusercontent.com/fixture"
	var transfers atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Host + r.URL.Path {
		case "api.github.com/repos/DevilfrostNad/Spire-Light/releases/latest":
			fmt.Fprintf(w, `{"tag_name":"v1.5.0","draft":false,"prerelease":false,"assets":[{
				"name":%q,"state":"uploaded","size":%d,"digest":"sha256:%s","browser_download_url":"https://%s"}]}`,
				name, len(data), digest, asset)
		case asset:
			http.Redirect(w, r, "https://"+cdn, http.StatusFound)
		case cdn:
			w.Header().Set("Content-Length", fmt.Sprint(len(data)))
			if transfers.Add(1) == 1 {
				// Closing before the advertised length gives the client unexpected EOF.
				w.Write(data[:len(data)/2])
				return
			}
			w.Write(data)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	saved := http.DefaultTransport
	http.DefaultTransport = updateLoopback{server}
	defer func() { http.DefaultTransport = saved }()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	release, err := feed.Check(ctx, "1.5.0-preview.2")
	testOK(t, err)
	last := 0
	path, err := feed.Download(ctx, release, func(n int, _ string) { last = n })
	if err == nil || path != "" || last <= 0 || last >= 96 || transfers.Load() != 1 {
		t.Fatalf("interrupted download: progress %d, attempts %d, error %v", last, transfers.Load(), err)
	}
	unchangedTest(t, temp, before)

	path, err = feed.Download(ctx, release, nil)
	testOK(t, err)
	called := false
	testOK(t, withVerifiedInstaller(ctx, path, release, func(cmd *exec.Cmd) error {
		called = true
		if cmd.Path != path || !slices.Equal(cmd.Args, []string{path, "--apply-release", version, digest}) {
			t.Error("unexpected handoff")
		}
		checkReadLock(t, path)
		return nil
	}))
	if !called || transfers.Load() != 2 {
		t.Fatal("expected a single retry and a verified handoff")
	}
	testOK(t, feed.Cleanup(path))
	unchangedTest(t, temp, before)
}
