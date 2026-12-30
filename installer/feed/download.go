package feed

import (
	"context"
	"crypto/sha256"
	"debug/pe"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// TempPrefix identifies a fresh folder dedicated to a single update.
const TempPrefix = "SpireLight-Update-"

var (
	tempFolder = regexp.MustCompile(`^` + TempPrefix + `[0-9]{1,10}$`)
	errPath    = errors.New("Недопустимый путь к временному установщику.")
	errCheck   = errors.New("Размер или SHA-256 установщика не совпал с данными GitHub. Загрузите обновление заново.")
)

func downloadURL(tag, name string) string {
	return "https://github.com/" + spire + "/releases/download/" + tag + "/" + name
}

func redirect(req *http.Request, via []*http.Request) error {
	if len(via) < 5 && req.URL.Scheme == "https" && req.URL.User == nil {
		switch req.URL.Host {
		case "release-assets.githubusercontent.com", "objects.githubusercontent.com", "github-releases.githubusercontent.com":
			return nil
		}
	}
	return errors.New("Неожиданный адрес загрузки обновления.")
}

func (r Release) approved() bool {
	return r.Newer && r.ticket != nil && r.Tag == "v"+r.Version &&
		r.URL == "https://github.com/"+spire+"/releases/tag/"+r.Tag &&
		*r.ticket == (binaryInfo{r.Name, r.Tag, r.SHA256, r.Size})
}

// Resolve the system temp root before creating a directory. Never accept a
// release-supplied path, a nested child or a directory symlink for cleanup.
func tempRoot() (string, error) {
	dir := os.TempDir()
	if !filepath.IsAbs(dir) {
		return "", errPath
	}
	return filepath.EvalSymlinks(dir)
}

func checkPath(path string, allowPreviewCleanup bool) (os.FileInfo, error) {
	base, err := tempRoot()
	if err != nil {
		return nil, err
	}
	dir := filepath.Dir(path)
	name := filepath.Base(path)
	ver := strings.TrimSuffix(strings.TrimPrefix(name, "Spire-Light-Setup-"), "-x64.exe")
	// A locally launched preview can finish its own handoff. Keep both
	// checks in Verify restricted to downloads with stable filenames.
	number := ver
	if allowPreviewCleanup {
		if m := preview.FindStringSubmatch(ver); m != nil {
			number = m[1]
		}
	}
	if path != filepath.Clean(path) || filepath.Dir(dir) != base || !tempFolder.MatchString(filepath.Base(dir)) ||
		!stable.MatchString(number) || name != "Spire-Light-Setup-"+ver+"-x64.exe" {
		return nil, errPath
	}
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil || resolved != dir {
		return nil, errPath
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, errPath
	}
	return info, nil
}

// Cleanup deletes only this updater's EXE and its directory if empty.
// A caller should wait for the installer to exit before calling Cleanup.
func Cleanup(path string) error {
	if _, err := checkPath(path, true); err != nil {
		return err
	}
	if err := os.Remove(path); err != nil {
		return err
	}
	return os.Remove(filepath.Dir(path))
}

type cancellable struct {
	ctx context.Context
	src io.Reader
}

func (r cancellable) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.src.Read(p)
}

// Verify may be called again immediately before dispatching the installer.
func Verify(ctx context.Context, r Release, path string) error {
	if !r.approved() || filepath.Base(path) != r.Name {
		return errAsset
	}
	info, err := checkPath(path, false)
	if err != nil {
		return err
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) || opened.Size() != r.Size {
		return errCheck
	}
	hash := sha256.New()
	n, err := io.Copy(hash, cancellable{ctx, io.LimitReader(f, r.Size+1)})
	if err != nil {
		return err
	}
	if n != r.Size || fmt.Sprintf("%x", hash.Sum(nil)) != r.SHA256 {
		return errCheck
	}
	// Parse the PE only after verifying the file against the GitHub digest.
	image, err := pe.NewFile(f)
	if err != nil {
		return errors.New("В файле нет установщика Windows.")
	}
	defer image.Close()
	header, ok := image.OptionalHeader.(*pe.OptionalHeader64)
	if !ok || image.Machine != pe.IMAGE_FILE_MACHINE_AMD64 || image.Characteristics&pe.IMAGE_FILE_EXECUTABLE_IMAGE == 0 ||
		image.Characteristics&pe.IMAGE_FILE_DLL != 0 || header.Subsystem != pe.IMAGE_SUBSYSTEM_WINDOWS_GUI || header.AddressOfEntryPoint == 0 {
		return errors.New("Для установки требуется приложение Windows x64.")
	}
	after, err := checkPath(path, false)
	if err != nil || !os.SameFile(after, opened) || after.Size() != r.Size || !after.ModTime().Equal(opened.ModTime()) {
		return errPath
	}
	return ctx.Err()
}

// Download requires the newer release from Check, after the player has
// agreed to this specific update. It returns an absolute path and never
// runs the executable. The caller owns cleanup on success.
func Download(ctx context.Context, r Release, report func(int, string)) (string, error) {
	return download(ctx, r, report, nil)
}

func download(ctx context.Context, r Release, report func(int, string), transport http.RoundTripper) (string, error) {
	if !r.approved() {
		return "", errAsset
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if report == nil {
		report = func(int, string) {}
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	req, err := request(ctx, downloadURL(r.Tag, r.Name))
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept-Encoding", "identity")
	report(0, "Подключение к GitHub")
	if err = ctx.Err(); err != nil {
		return "", err
	}
	if defaultHTTP, ok := http.DefaultTransport.(*http.Transport); ok && transport == nil {
		t := defaultHTTP.Clone()
		t.ResponseHeaderTimeout = 30 * time.Second
		defer t.CloseIdleConnections()
		transport = t
	}
	client := http.Client{Transport: transport, CheckRedirect: redirect}
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", errors.New("Не удалось скачать обновление с GitHub. Проверьте подключение.")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GitHub вернул код %d при загрузке обновления.", resp.StatusCode)
	}
	if resp.ContentLength >= 0 && resp.ContentLength != r.Size {
		return "", errCheck
	}
	base, err := tempRoot()
	if err != nil {
		return "", err
	}
	dir, err := os.MkdirTemp(base, TempPrefix)
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, r.Name)
	part := path + ".part"
	keep, moved := false, false
	defer func() {
		if !keep {
			if moved {
				_ = os.Remove(path)
			} else {
				_ = os.Remove(part)
			}
			_ = os.Remove(dir)
		}
	}()
	out, err := os.OpenFile(part, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", err
	}
	// Keep an incomplete or corrupt transfer as .part. Verify reads the
	// actual file again after the rename, before the caller can start it.
	hash := sha256.New()
	dest := io.MultiWriter(out, hash)
	last := 0
	var done int64
	src := io.LimitReader(cancellable{ctx, resp.Body}, r.Size+1)
	buf := make([]byte, 128<<10)
	for {
		n, readErr := src.Read(buf)
		if n > 0 {
			done += int64(n)
			if done > r.Size {
				err = errCheck
				break
			}
			if _, err = dest.Write(buf[:n]); err != nil {
				break
			}
			pct := int(95 * done / r.Size)
			if pct > last {
				last = pct
				report(pct, fmt.Sprintf("Загрузка Spire Light %s · %.1f из %.1f МБ", r.Version, float64(done)/1e6, float64(r.Size)/1e6))
			}
		}
		if readErr != nil {
			if readErr != io.EOF {
				err = errors.New("Загрузка прервалась. Повторите попытку.")
			}
			break
		}
	}
	closed := out.Close()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		return "", err
	}
	if closed != nil {
		return "", closed
	}
	if done != r.Size || fmt.Sprintf("%x", hash.Sum(nil)) != r.SHA256 {
		return "", errCheck
	}
	if err = os.Rename(part, path); err != nil {
		return "", err
	}
	moved = true
	report(96, "Проверка SHA-256 и формата установщика")
	if err = Verify(ctx, r, path); err != nil {
		return "", err
	}
	report(100, "Обновление проверено")
	if err = ctx.Err(); err != nil {
		return "", err
	}
	keep = true
	return path, nil
}
