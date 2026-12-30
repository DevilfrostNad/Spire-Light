// Package feed reads stable GitHub releases. Only an explicit Download call
// fetches a binary. This package never starts a process or modifies an install.
package feed

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	spire    = "DevilfrostNad/Spire-Light"
	kjk      = "kjk-engine/kjk"
	maxJSON  = 2 << 20
	maxSetup = 2 << 30
	marker   = "<!-- spire-light-components:"
)

var (
	stable     = regexp.MustCompile(`^(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})$`)
	key        = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)
	errRelease = errors.New("Нет подходящего стабильного выпуска на GitHub.")
	errAsset   = errors.New("Для выпуска нет проверяемого установщика Spire Light x64.")
)

// Release distinguishes an upstream announcement (no binary) from the
// complete Spire Light distribution. Only a newer distribution carries an
// internal download ticket bound to the exact GitHub metadata shown to the user.
type Release struct {
	Tag, Version, URL, Name, SHA256 string
	Size                            int64
	Newer                           bool
	Components                      map[string]string
	ticket                          *binaryInfo
}

type binaryInfo struct {
	name, tag, digest string
	size              int64
}

// Only an installed preview can be compared with its future stable release.
// A preview is never a download candidate, even if a remote tag or its flags
// are malformed.
var preview = regexp.MustCompile(`^([0-9.]+)-preview\.[1-9][0-9]{0,5}$`)

func installedVersion(current string) (string, bool) {
	current = strings.TrimPrefix(current, "v")
	if m := preview.FindStringSubmatch(current); m != nil {
		return m[1], true
	}
	return current, false
}

// Newer only accepts a stable X.Y.Z as the available version.
func Newer(available, current string) bool {
	a := stable.FindStringSubmatch(strings.TrimPrefix(available, "v"))
	base, testing := installedVersion(current)
	b := stable.FindStringSubmatch(base)
	if a == nil || b == nil {
		return false
	}
	for n := 1; n <= 3; n++ {
		x, _ := strconv.Atoi(a[n])
		y, _ := strconv.Atoi(b[n])
		if x != y {
			return x > y
		}
	}
	return testing
}

// A standalone line in the release notes may describe the bundled versions:
// <!-- spire-light-components: {"launcher":"1.2.0","kjk":"0.26.1","full":"0.2.0"} -->
// Ignore missing or malformed annotations. They are never used as sources.
func components(body string) map[string]string {
	if strings.Count(body, marker) != 1 {
		return nil
	}
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, marker) || !strings.HasSuffix(line, "-->") {
			continue
		}
		var result map[string]string
		content := strings.TrimSuffix(strings.TrimPrefix(line, marker), "-->")
		if len(content) > 4096 || json.Unmarshal([]byte(content), &result) != nil || len(result) > 64 {
			return nil
		}
		for name, version := range result {
			if !key.MatchString(name) || !stable.MatchString(version) {
				return nil
			}
		}
		return result
	}
	return nil
}

func parse(data []byte, repo, current string) (Release, error) {
	var info struct {
		Tag               string `json:"tag_name"`
		Draft, Prerelease *bool
		Body              string
		Assets            []struct {
			Name, State, Digest string
			Size                int64
			URL                 string `json:"browser_download_url"`
		}
	}
	if len(data) > maxJSON || json.Unmarshal(data, &info) != nil || info.Draft == nil || *info.Draft || info.Prerelease == nil || *info.Prerelease || !strings.HasPrefix(info.Tag, "v") {
		return Release{}, errRelease
	}
	version := info.Tag[1:]
	base, testing := installedVersion(current)
	if !stable.MatchString(version) || !stable.MatchString(base) || testing && repo != spire {
		return Release{}, errRelease
	}
	r := Release{Tag: info.Tag, Version: version, URL: "https://github.com/" + repo + "/releases/tag/" + info.Tag, Newer: Newer(version, current)}
	if repo == kjk {
		return r, nil
	}
	if repo != spire {
		return Release{}, errRelease
	}
	r.Components = components(info.Body)
	name := "Spire-Light-Setup-" + version + "-x64.exe"
	for _, a := range info.Assets {
		if a.Name != name {
			continue
		}
		digest, ok := strings.CutPrefix(a.Digest, "sha256:")
		if !ok || len(digest) != 64 || r.Name != "" || a.Size <= 0 || a.Size > maxSetup || a.State != "uploaded" || a.URL != downloadURL(r.Tag, name) {
			return Release{}, errAsset
		}
		if _, err := hex.DecodeString(digest); err != nil {
			return Release{}, errAsset
		}
		r.Name, r.Size, r.SHA256 = name, a.Size, strings.ToLower(digest)
	}
	if r.Name == "" {
		return Release{}, errAsset
	}
	if r.Newer {
		r.ticket = &binaryInfo{r.Name, r.Tag, r.SHA256, r.Size}
	}
	return r, nil
}

func request(ctx context.Context, url string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Spire-Light-Launcher")
	return req, nil
}

func latest(ctx context.Context, repo, current string, transport http.RoundTripper) (Release, error) {
	req, err := request(ctx, "https://api.github.com/repos/"+repo+"/releases/latest")
	if err != nil {
		return Release{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	client := http.Client{Timeout: 10 * time.Second, Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return Release{}, ctx.Err()
		}
		return Release{}, errors.New("GitHub недоступен. Можно играть без сети.")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Release{}, fmt.Errorf("GitHub вернул код %d. Повторите позже.", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxJSON+1))
	if ctx.Err() != nil {
		return Release{}, ctx.Err()
	}
	if err != nil {
		return Release{}, errors.New("Не удалось получить сведения о выпуске GitHub.")
	}
	return parse(data, repo, current)
}

// Check fetches the latest stable Spire Light release, without downloading it.
func Check(ctx context.Context, current string) (Release, error) {
	return latest(ctx, spire, current, nil)
}

// Upstream checks the latest KJK version for display only. An upstream
// binary cannot replace the customized build bundled with Spire Light.
func Upstream(ctx context.Context, current string) (Release, error) {
	return latest(ctx, kjk, current, nil)
}
