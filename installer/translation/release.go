// Package translation reads the KOTOR I translation's author page and Yandex
// Disk metadata. The archive is saved only on an explicit call to Download.
package translation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const (
	pageURL        = "https://rgmvo.ru/game/star-wars-knights-of-the-old-republic/"
	resourceURL    = "https://cloud-api.yandex.net/v1/disk/public/resources"
	fileName       = "SW_KotOR_Rus_Snd.zip"
	originalSHA    = "514492f111b49e7e792334780777370d64ef186e30abcb2b1896c1a0a4802a10"
	originalSize   = 3017559956
	maxSize        = 8 << 30
	versionPattern = `[1-9][0-9]{0,3}(?:\.(?:0|[1-9][0-9]{0,3})){1,2}`
)

var (
	versionField = regexp.MustCompile(`(?i)<dt\b[^>]*>\s*Версия\s+русификатора\s*:\s*</dt>\s*<dd\b[^>]*>\s*(` + versionPattern + `)(?:\s+от\s+[0-9]{2}\.[0-9]{2}\.[0-9]{4})?\s*</dd>`)
	history      = regexp.MustCompile(`(?i)<strong>\s*Версия\s+(` + versionPattern + `)\s+от\s+([0-9]{2}\.[0-9]{2}\.[0-9]{4})\s*</strong>`)
	downloadList = regexp.MustCompile(`(?is)<p\b[^>]*>\s*Скачать\s*</p>\s*<ul\b[^>]*>(.*?)</ul>`)
	diskAnchor   = regexp.MustCompile(`<a\b[^>]*?\shref\s*=\s*["'](https://disk\.yandex\.ru/d/[A-Za-z0-9_-]{8,100})["']`)
	publicKey    = regexp.MustCompile(`^https://disk\.yandex\.ru/d/[A-Za-z0-9_-]{8,100}$`)
	shaText      = regexp.MustCompile(`^[a-f0-9]{64}$`)
	validVersion = regexp.MustCompile(`^` + versionPattern + `$`)
)

// Version and Changelog are independent claims on the author's page. SHA256
// identifies the actual file. A future release is checked against Yandex Disk's
// metadata, not against a signature from the authors.
type Release struct {
	Version, Changelog, SHA256 string
	Size                       int64
	key                        string
}

func (r Release) validate() error {
	if !validVersion.MatchString(r.Version) || !publicKey.MatchString(r.key) || !shaText.MatchString(r.SHA256) || r.Size < 22 || r.Size > maxSize {
		return errors.New("Метаданные архива русификатора неполны или неверны.")
	}
	if (r.Version == "1.0" || r.Version == "1.0.0") && (r.SHA256 != originalSHA || r.Size != originalSize) {
		return errors.New("Архив MVO 1.0 изменился. Загрузка заблокирована до проверки новой версии.")
	}
	return nil
}

// parsePage uses the visible version field and the download buttons only.
// The page also contains Yandex links to unrelated patches and instructions.
func parsePage(page string) (Release, error) {
	versions := versionField.FindAllStringSubmatch(page, 2)
	lists := downloadList.FindAllStringSubmatch(page, 2)
	if len(versions) != 1 || len(lists) != 1 {
		return Release{}, errors.New("Не удалось определить версию русификатора на странице MVO.")
	}
	links := diskAnchor.FindAllStringSubmatch(lists[0][1], 2)
	if len(links) != 1 {
		return Release{}, errors.New("На странице MVO нет однозначной ссылки на архив Яндекс Диска.")
	}
	r := Release{Version: versions[0][1], key: links[0][1]}
	// In the site's embedded JSON, tag delimiters may be escaped as Unicode.
	text := strings.NewReplacer(`\u003C`, "<", `\u003E`, ">", `\u003c`, "<", `\u003e`, ">").Replace(page)
	var last time.Time
	for _, m := range history.FindAllStringSubmatch(text, -1) {
		if date, err := time.Parse("02.01.2006", m[2]); err == nil && date.After(last) {
			r.Changelog = m[1]
			last = date
		}
	}
	return r, nil
}

// service permits isolated, network-free tests of the complete request chain.
type service struct {
	transport http.RoundTripper
	idle      time.Duration
	available func(string) (uint64, bool)
}

func Check(ctx context.Context) (Release, error) { return (service{}).check(ctx) }
func (s service) check(ctx context.Context) (Release, error) {
	body, err := s.metadata(ctx, pageURL, "Сайт MVO")
	if err != nil {
		return Release{}, err
	}
	r, err := parsePage(string(body))
	if err != nil {
		return Release{}, err
	}
	raw, err := s.metadata(ctx, resourceURL+"?public_key="+url.QueryEscape(r.key), "Яндекс Диск")
	if err != nil {
		return Release{}, err
	}
	var info struct {
		Name, Type, SHA256 string
		Size               int64
	}
	if json.Unmarshal(raw, &info) != nil || info.Name != fileName || info.Type != "file" {
		return Release{}, errors.New("По ссылке MVO не найден ожидаемый ZIP для KOTOR I.")
	}
	r.Size = info.Size
	r.SHA256 = strings.ToLower(info.SHA256)
	if err = r.validate(); err != nil {
		return Release{}, err
	}
	return r, nil
}

func (s service) metadata(ctx context.Context, address, source string) ([]byte, error) {
	client := http.Client{Transport: s.transport, Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := request(ctx, &client, address)
	if err != nil {
		return nil, transferError(ctx, source+" недоступен. Повторите позже.")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s вернул код %d. Повторите позже.", source, res.StatusCode)
	}
	const limit = 2 << 20
	body, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || len(body) > limit {
		return nil, transferError(ctx, "Не удалось получить данные о русификаторе.")
	}
	return body, nil
}

func request(ctx context.Context, c *http.Client, address string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Spire-Light-Launcher")
	req.Header.Set("Accept-Encoding", "identity")
	return c.Do(req)
}

// net/http errors can contain the signed temporary URL. Do not return or log them.
func transferError(ctx context.Context, msg string) error {
	switch ctx.Err() {
	case context.Canceled:
		return errors.New("Загрузка отменена.")
	case context.DeadlineExceeded:
		return errors.New("Время ожидания истекло. Повторите позже.")
	}
	return errors.New(msg)
}
