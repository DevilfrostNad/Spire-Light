package community

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// Only GitHub's dedicated release storage may receive a redirected GET.
// In particular, do not accept arbitrary user content or a second repo.
func redirect(req *http.Request, via []*http.Request) error {
	u := req.URL
	if len(via) <= 4 && u.Scheme == "https" && u.User == nil && u.Fragment == "" {
		switch u.Host {
		case "release-assets.githubusercontent.com", "objects.githubusercontent.com", "github-releases.githubusercontent.com":
			return nil
		}
	}
	return invalid
}

// Download writes one verified ZIP to the caller's fresh, empty folder.
// It never extracts, installs or runs its contents. Callers must still
// enforce their own import rules on the individual entries.
func Download(ctx context.Context, r Release, folder string, progress func(int, string)) (string, error) {
	return download(ctx, r, folder, progress, nil)
}

func download(ctx context.Context, r Release, folder string, progress func(int, string), transport http.RoundTripper) (string, error) {
	if !r.valid() {
		return "", invalid
	}
	if ctx.Err() != nil {
		return "", networkError(ctx)
	}
	if st, err := os.Lstat(folder); err != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("Не найдена временная папка загрузки.")
	}
	if files, err := os.ReadDir(folder); err != nil || len(files) != 0 {
		return "", errors.New("Для загрузки нужна пустая временная папка.")
	}
	if progress == nil {
		progress = func(int, string) {}
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.checked.Address, nil)
	if err != nil {
		return "", invalid
	}
	req.Header.Set("Accept-Encoding", "identity")
	req.Header.Set("User-Agent", "Spire-Light-Launcher")
	progress(0, "Запрашиваем архив версии "+r.Version)
	client := http.Client{Transport: transport, CheckRedirect: redirect}
	resp, err := client.Do(req)
	if err != nil {
		return "", networkError(ctx)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GitHub не вернул архив (HTTP %d).", resp.StatusCode)
	}
	if resp.ContentLength >= 0 && resp.ContentLength != r.Size {
		return "", errors.New("Размер архива не совпадает с данными выпуска.")
	}
	path := filepath.Join(folder, r.checked.Name)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "", fmt.Errorf("Не удалось создать файл архива. %w", err)
	}
	keep := false
	defer func() {
		if !keep {
			os.Remove(path)
		}
	}()
	hash := sha256.New()
	out := io.MultiWriter(f, hash)
	in := io.LimitReader(resp.Body, r.Size+1)
	buf := make([]byte, 128<<10)
	var total int64
	last := 0
	for ctx.Err() == nil {
		n, e := in.Read(buf)
		if n > 0 {
			if _, err = out.Write(buf[:n]); err != nil {
				break
			}
			total += int64(n)
			if p := int(min(total, r.Size) * 98 / r.Size); p > last {
				progress(p, fmt.Sprintf("Загрузка архива · %d%%", p))
				last = p
			}
		}
		if e != nil {
			if e != io.EOF {
				err = networkError(ctx)
			}
			break
		}
	}
	closeErr := f.Close()
	if ctx.Err() != nil {
		return "", networkError(ctx)
	}
	if err != nil {
		return "", fmt.Errorf("Не удалось сохранить архив. %w", err)
	}
	if closeErr != nil {
		return "", fmt.Errorf("Не удалось завершить запись архива. %w", closeErr)
	}
	progress(99, "Проверка SHA-256 и формата ZIP")
	if total != r.Size || fmt.Sprintf("%x", hash.Sum(nil)) != r.SHA256 {
		return "", errors.New("Проверка размера или SHA-256 архива не пройдена. Повторите загрузку.")
	}
	z, err := zip.OpenReader(path)
	if err != nil {
		return "", errors.New("Файл выпуска не является корректным архивом ZIP.")
	}
	if err = z.Close(); err != nil || len(z.File) == 0 {
		return "", errors.New("Архив повреждён или пуст.")
	}
	if ctx.Err() != nil {
		return "", networkError(ctx)
	}
	keep = true
	progress(100, "Архив проверен")
	return path, nil
}
