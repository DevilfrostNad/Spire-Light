// Package community checks a small allowlist of public GitHub releases.
// No account, local game data or installation path is sent to GitHub.
package community

import (
	"context"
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
	jcRepo    = "JCarter426/KOTOR1-Republic-Soldier"
	spireRepo = "DevilfrostNad/Spire-Light"
	// GitHub asset 334862361, from the author's release on 2025-12-31.
	jcSHA      = "8e38d79359888df01160929815dc8d87e82a6997ff1f79ea7f8615484581717e"
	jcSize     = 2103921
	maxArchive = 256 << 20
	maxJSON    = 2 << 20
)

// Release describes one ZIP. Version omits the v prefix. SHA256 is lowercase
// hex. Pass the original value returned by Check or Supplements to Download.
type Release struct {
	Version, SHA256, Key string
	Size                 int64
	// Bind the public values to the exact file checked. A supplement's
	// version is independent of its parent release tag.
	checked asset
}

type asset struct {
	Name, State, Digest string
	Size                int64
	Address             string `json:"browser_download_url"`
}

type listing struct {
	Tag               string `json:"tag_name"`
	Page              string `json:"html_url"`
	Draft, Prerelease *bool
	Assets            []asset
}

var (
	tagPattern    = regexp.MustCompile(`^v(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})$`)
	digestPattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	invalid       = errors.New("GitHub вернул некорректные данные выпуска. Загрузка остановлена.")
)

func repo(key string) string {
	switch key {
	case "jc":
		return jcRepo
	case "hills", "panels":
		return spireRepo
	}
	return ""
}

func name(key, version string) string {
	if key == "jc" {
		return "KOTOR1-Republic-Soldier_v" + version + ".zip"
	}
	return "sl-" + key + "-" + version + ".zip"
}

func (r Release) valid() bool {
	return repo(r.Key) != "" && r.checked.Address != "" && r.checked.Name == name(r.Key, r.Version) &&
		r.checked.Size == r.Size && r.checked.Digest == "sha256:"+r.SHA256
}

// Check resolves one of jc, hills or panels from the publisher's most
// recent stable release. This never downloads the archive.
func Check(ctx context.Context, key string) (Release, error) {
	return check(ctx, key, nil)
}

func check(ctx context.Context, key string, transport http.RoundTripper) (Release, error) {
	owner := repo(key)
	if owner == "" {
		return Release{}, errors.New("Неизвестный пакет.")
	}
	set, err := latest(ctx, owner, transport)
	if err != nil {
		return Release{}, err
	}
	r, ok := set[key]
	if !ok {
		return Release{}, errors.New("В последнем выпуске автора пока нет этого пакета.")
	}
	return r, nil
}

// Supplements checks both optional Spire Light packs in one request.
// A missing pack is omitted from the map, including before first release.
func Supplements(ctx context.Context) (map[string]Release, error) {
	return latest(ctx, spireRepo, nil)
}

func latest(ctx context.Context, owner string, transport http.RoundTripper) (map[string]Release, error) {
	if ctx.Err() != nil {
		return nil, networkError(ctx)
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/repos/"+owner+"/releases/latest", nil)
	if err != nil {
		return nil, invalid
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Spire-Light-Launcher")
	client := http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return nil, networkError(ctx)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Не удалось проверить выпуск на GitHub (HTTP %d). Повторите позже.", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxJSON+1))
	if err != nil || ctx.Err() != nil {
		return nil, networkError(ctx)
	}
	if len(data) > maxJSON {
		return nil, invalid
	}
	return parse(data, owner)
}

func networkError(ctx context.Context) error {
	switch ctx.Err() {
	case context.Canceled:
		return context.Canceled
	case context.DeadlineExceeded:
		return fmt.Errorf("Истекло время ожидания ответа GitHub. %w", ctx.Err())
	default:
		return errors.New("Не удалось получить данные с GitHub. Проверьте подключение и повторите попытку.")
	}
}

func parse(data []byte, owner string) (map[string]Release, error) {
	var l listing
	base := "https://github.com/" + owner + "/releases/"
	if json.Unmarshal(data, &l) != nil || l.Draft == nil || *l.Draft || l.Prerelease == nil || *l.Prerelease ||
		l.Assets == nil || !tagPattern.MatchString(l.Tag) || l.Page != base+"tag/"+l.Tag {
		return nil, invalid
	}
	result := map[string]Release{}
	for _, a := range l.Assets {
		var key, version string
		switch {
		case owner == jcRepo && a.Name == name("jc", l.Tag[1:]):
			key, version = "jc", l.Tag[1:]
			// Reject rollbacks before 1.4.0. A replacement of 1.4.0 must never
			// silently inherit trust. New stable versions use the GitHub digest.
			parts := tagPattern.FindStringSubmatch(l.Tag)
			major, _ := strconv.Atoi(parts[1])
			minor, _ := strconv.Atoi(parts[2])
			if major < 1 || major == 1 && minor < 4 {
				return nil, invalid
			}
			if version == "1.4.0" && (a.Digest != "sha256:"+jcSHA || a.Size != jcSize) {
				return nil, invalid
			}
		case owner == spireRepo && strings.HasSuffix(a.Name, ".zip"):
			for _, k := range []string{"hills", "panels"} {
				if v, ok := strings.CutPrefix(a.Name, "sl-"+k+"-"); ok {
					key, version = k, strings.TrimSuffix(v, ".zip")
					break
				}
			}
		}
		if key == "" {
			continue
		}
		_, duplicate := result[key]
		expected := base + "download/" + l.Tag + "/" + name(key, version)
		if duplicate || !tagPattern.MatchString("v"+version) || a.Address != expected || a.State != "uploaded" ||
			a.Size <= 0 || a.Size > maxArchive || !digestPattern.MatchString(a.Digest) {
			return nil, invalid
		}
		result[key] = Release{Key: key, Version: version, Size: a.Size, SHA256: strings.TrimPrefix(a.Digest, "sha256:"), checked: a}
	}
	return result, nil
}
