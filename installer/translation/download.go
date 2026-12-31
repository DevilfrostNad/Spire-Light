package translation

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var storageHost = regexp.MustCompile(`^[a-z0-9-]+\.storage\.yandex\.net$`)

// Only Yandex Disk may issue the original signed download link. Redirects
// may continue to a Disk storage host. No cookies or referers are sent.
func diskURL(u *url.URL, redirect bool) bool {
	if u == nil || u.Scheme != "https" || u.User != nil || u.Fragment != "" || u.Host != u.Hostname() {
		return false
	}
	host := strings.ToLower(u.Host)
	return host == "downloader.disk.yandex.ru" || redirect && (host == "downloader.dst.yandex.ru" || storageHost.MatchString(host))
}

func (s service) link(ctx context.Context, r Release) (string, error) {
	body, err := s.metadata(ctx, resourceURL+"/download?public_key="+url.QueryEscape(r.key), "Яндекс Диск")
	if err != nil {
		return "", err
	}
	var link struct {
		Href, Method string
		Templated    bool
	}
	err = json.Unmarshal(body, &link)
	target, parseErr := url.Parse(link.Href)
	if err != nil || parseErr != nil || !diskURL(target, false) || (link.Method != "" && link.Method != "GET") || link.Templated {
		return "", errors.New("Яндекс Диск не выдал допустимую ссылку на архив.")
	}
	return link.Href, nil
}

// Download writes an unmodified ZIP in an existing empty staging folder.
// It never extracts files or runs the third-party installer.
func Download(ctx context.Context, r Release, folder string, progress func(int, string)) (string, error) {
	return (service{idle: 45 * time.Second, available: availableBytes}).download(ctx, r, folder, progress)
}

func (s service) download(ctx context.Context, r Release, folder string, progress func(int, string)) (string, error) {
	if err := r.validate(); err != nil {
		return "", err
	}
	folder, err := filepath.Abs(folder)
	if err != nil {
		return "", errors.New("Не удалось определить папку загрузки.")
	}
	st, err := os.Lstat(folder)
	if err != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("Для загрузки нужна отдельная папка.")
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	// Avoid starting a multi-gigabyte transfer that cannot fit. A failed
	// estimate need not block the user. Space can still change mid-write.
	if s.available != nil {
		if free, known := s.available(folder); known && free < uint64(r.Size) {
			const mib = 1 << 20
			return "", fmt.Errorf("Для ZIP перевода нужно %d МиБ. Доступно %d МиБ. Освободите место в разделе с папкой загрузки.", (r.Size+mib-1)/mib, free/mib)
		}
	}
	link, err := s.link(ctx, r)
	if err != nil {
		return "", err
	}
	client := http.Client{Transport: s.transport, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		req.Header.Del("Referer")
		if len(via) > 4 || !diskURL(req.URL, true) {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	// Allow slow multi-gigabyte downloads, but bound idle time during connection,
	// redirects and body reads. Cancellation interrupts a blocked network read.
	active, cancel := context.WithCancel(ctx)
	defer cancel()
	timer := time.AfterFunc(s.idle, cancel)
	defer timer.Stop()
	res, err := request(active, &client, link)
	if err != nil {
		return "", transferError(ctx, "Не удалось начать загрузку ZIP с Яндекс Диска.")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("Яндекс Диск вернул код %d. Повторите позже.", res.StatusCode)
	}
	if res.ContentLength >= 0 && res.ContentLength != r.Size {
		return "", errors.New("Размер ответа Яндекс Диска отличается от размера ZIP.")
	}
	path := filepath.Join(folder, fileName)
	out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "", errors.New("Не удалось создать ZIP. Проверьте папку загрузки.")
	}
	success := false
	defer func() {
		if !success {
			out.Close()
			os.Remove(path)
		}
	}()
	digest := sha256.New()
	buf := make([]byte, 256<<10)
	var header []byte
	var total int64
	last := -1
	for {
		n, readErr := res.Body.Read(buf)
		if active.Err() != nil {
			return "", transferError(ctx, "Яндекс Диск не отвечает. Повторите загрузку.")
		}
		if n > 0 {
			timer.Reset(s.idle)
			total += int64(n)
			if total > r.Size {
				return "", errors.New("Полученный файл больше ожидаемого архива.")
			}
			if len(header) < 4 {
				header = append(header, buf[:min(n, 4-len(header))]...)
			}
			if _, err = out.Write(buf[:n]); err != nil {
				return "", errors.New("Не удалось записать ZIP. Проверьте свободное место.")
			}
			digest.Write(buf[:n])
			percent := min(99, int(100*total/r.Size))
			if progress != nil && percent > last {
				last = percent
				progress(percent, "Загружаем русификатор MVO…")
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return "", transferError(ctx, "Соединение с Яндекс Диском прервано. Повторите загрузку.")
		}
	}
	timer.Stop()
	if total != r.Size || !bytes.Equal(header, []byte{'P', 'K', 3, 4}) || hex.EncodeToString(digest.Sum(nil)) != r.SHA256 {
		return "", errors.New("Проверка ZIP не пройдена. Не совпал размер, формат или SHA-256.")
	}
	if out.Sync() != nil || out.Close() != nil {
		return "", errors.New("Не удалось сохранить ZIP. Проверьте свободное место.")
	}
	if ctx.Err() != nil {
		return "", transferError(ctx, "Загрузка прервана.")
	}
	success = true
	if progress != nil {
		progress(100, "Размер и SHA-256 архива проверены.")
	}
	return path, nil
}
