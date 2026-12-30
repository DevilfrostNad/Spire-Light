package lighting

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// KJK 0.26.1 reads bake format 3. Pin the corresponding release instead
// of following "latest", which is an engine release. Values are from
// https://api.github.com/repos/kjk-engine/kjk/releases/tags/lighting-2.
const (
	ReleaseURL   = "https://github.com/kjk-engine/kjk/releases/tag/lighting-2"
	downloadURL  = "https://github.com/kjk-engine/kjk/releases/download/lighting-2/"
	ArchiveSize  = 1_363_519_668
	ArchiveName  = "kjk-lighting-k1-c1.zip"
	ManifestName = "kjk-lighting-k1-c1.manifest-2.txt"
)

type asset struct {
	name string
	size int64
	sha  string
}
type release struct{ sums, manifest, archive asset }

var official = release{
	sums:     asset{"SHA256SUMS", 559, "f5bd7dcabe414939773b683c6acb5e29397342a513d86ac37ed2a1c37429544f"},
	manifest: asset{ManifestName, 879629, "7a137aa0b8010139174bc4e45d4714b3c8b4d5fa2c85b87515469b270cc12fdd"},
	archive:  asset{ArchiveName, ArchiveSize, "bd8a0a619af4e70259d36ae70b833eb78f414d64fdf4ea93b9c06a2fbccac4ec"},
}

type source func(context.Context, asset) (io.ReadCloser, error)

func redirect(req *http.Request, via []*http.Request) error {
	if len(via) < 5 && req.URL.Scheme == "https" && req.URL.User == nil {
		switch req.URL.Host {
		case "release-assets.githubusercontent.com", "objects.githubusercontent.com", "github-releases.githubusercontent.com":
			return nil
		}
	}
	return errors.New("Неожиданный адрес загрузки пакета KJK.")
}

func remote(client *http.Client) source {
	return func(ctx context.Context, a asset) (io.ReadCloser, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL+a.name, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "Spire-Light")
		req.Header.Set("Accept-Encoding", "identity")
		resp, err := client.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, fmt.Errorf("Не удалось получить %s с GitHub. Проверьте подключение или выберите локальную папку.", a.name)
		}
		if resp.StatusCode != http.StatusOK || (resp.ContentLength >= 0 && resp.ContentLength != a.size) {
			resp.Body.Close()
			return nil, fmt.Errorf("GitHub не вернул ожидаемый файл %s (HTTP %d).", a.name, resp.StatusCode)
		}
		return resp.Body, nil
	}
}

func local(folder string) source {
	return func(_ context.Context, a asset) (io.ReadCloser, error) {
		path := filepath.Join(folder, a.name)
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() || info.Size() != a.size {
			return nil, fmt.Errorf("Выберите папку с полным набором lighting-2. Проверьте файл %s.", a.name)
		}
		return os.Open(path)
	}
}

// Stream to a private, disposable directory. This also isolates a local
// import from subsequent edits to the player's original files.
func stage(ctx context.Context, from source, dir string, a asset, progress func(int64)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	in, err := from(ctx, a)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(filepath.Join(dir, a.name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	hash := sha256.New()
	dest := io.MultiWriter(out, hash)
	buf := make([]byte, 128<<10)
	src := io.LimitReader(in, a.size+1)
	var done int64
	for {
		if err = ctx.Err(); err != nil {
			break
		}
		n, readErr := src.Read(buf)
		if n > 0 {
			if _, err = dest.Write(buf[:n]); err != nil {
				break
			}
			done += int64(n)
			if progress != nil {
				progress(done)
			}
		}
		if readErr != nil {
			if readErr != io.EOF {
				err = readErr
			}
			break
		}
	}
	closeErr := out.Close()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return fmt.Errorf("Не удалось получить %s. %w", a.name, err)
	}
	if closeErr != nil {
		return closeErr
	}
	if done != a.size || fmt.Sprintf("%x", hash.Sum(nil)) != a.sha {
		return fmt.Errorf("Проверка SHA-256 не пройдена. Повторите загрузку %s.", a.name)
	}
	return nil
}

// Install fetches the official files only on explicit request. Cancelling
// ctx stops the download and preflight. Once KJK begins the final install,
// allow its old/partial directory swap to finish without killing it.
func Install(ctx context.Context, command Command, report func(int, string)) (State, error) {
	client := &http.Client{Timeout: 2 * time.Hour, CheckRedirect: redirect}
	return official.apply(ctx, command, remote(client), "Загрузка", report)
}

// Import uses a folder containing the unchanged official SHA256SUMS,
// ManifestName and ArchiveName. It never uses the network.
func Import(ctx context.Context, command Command, folder string, report func(int, string)) (State, error) {
	if strings.TrimSpace(folder) == "" {
		return State{}, errors.New("Укажите папку с файлами освещения KOTOR I.")
	}
	return official.apply(ctx, command, local(folder), "Импорт", report)
}

func (release release) apply(ctx context.Context, command Command, from source, action string, report func(int, string)) (State, error) {
	if !busy.CompareAndSwap(false, true) {
		return State{}, errBusy
	}
	defer busy.Store(false)
	if err := ctx.Err(); err != nil {
		return State{}, err
	}
	if report == nil {
		report = func(int, string) {}
	}
	dir, err := os.MkdirTemp("", "SpireLight-k1-")
	if err != nil {
		return State{}, err
	}
	defer os.RemoveAll(dir)
	report(1, "Проверка списка файлов KJK")
	if err = stage(ctx, from, dir, release.sums, nil); err != nil {
		return State{}, err
	}
	sums, err := os.ReadFile(filepath.Join(dir, release.sums.name))
	if err != nil {
		return State{}, err
	}
	for _, a := range []asset{release.manifest, release.archive} {
		if !strings.Contains("\n"+string(sums), "\n"+a.sha+"  "+a.name+"\n") {
			return State{}, fmt.Errorf("В SHA256SUMS нет ожидаемой записи для %s.", a.name)
		}
	}
	report(3, "Список локаций KOTOR I")
	if err = stage(ctx, from, dir, release.manifest, nil); err != nil {
		return State{}, err
	}
	manifest := filepath.Join(dir, release.manifest.name)
	archive := filepath.Join(dir, release.archive.name)
	report(5, "Проверка совместимости с KOTOR I")
	r, err := run(ctx, command, report, "check", manifest, "--game", "k1")
	if err != nil {
		return State{}, err
	}
	if _, err = r.coverage(); err != nil {
		return State{}, err
	}
	last := 24
	update := func(done int64) {
		pct := 25 + 60*done/release.archive.size
		if int(pct) > last {
			last = int(pct)
			report(last, fmt.Sprintf("%s освещения · %.1f из %.1f МБ", action, float64(done)/1e6, float64(release.archive.size)/1e6))
		}
	}
	update(0)
	if err = stage(ctx, from, dir, release.archive, update); err != nil {
		return State{}, err
	}
	if err = ctx.Err(); err != nil {
		return State{}, err
	}
	report(86, "KJK проверяет архив и устанавливает освещение")
	r, err = run(context.WithoutCancel(ctx), command, report, "install", manifest, archive)
	if err != nil {
		return State{}, err
	}
	s, err := r.coverage()
	if err != nil {
		return State{}, err
	}
	g, err := r.k1()
	if err != nil || g.Status != "installed" || g.Areas != s.Areas {
		return State{}, errFormat
	}
	s.Installed, s.Path, s.Archive = true, g.Path, release.archive.name
	report(100, fmt.Sprintf("Освещение установлено. Полностью совпало %d локаций, частично — %d из %d.", s.Matching, s.Partial, s.Areas))
	return s, nil
}
