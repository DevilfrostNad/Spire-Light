package steamcheck

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func steam(t *testing.T, appID int) (string, string) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "SteamApps", "common", "Котор "+fmt.Sprint(appID))
	if err := os.MkdirAll(filepath.Join(root, "SteamAssets"), 0755); err != nil {
		t.Fatal(err)
	}
	return root, filepath.Join(filepath.Dir(filepath.Dir(root)), fmt.Sprintf("appmanifest_%d.acf", appID))
}
func manifest(appID int, flags int, extra string) string {
	return fmt.Sprintf(`"AppState" {
 // "appid" "000"
 "appid" "%d"
 "installdir" "Котор %d"
 "LauncherPath" "C:\\Program Files (x86)\\Steam\\steam.exe"
 "LastOwner" "PRIVATE"
 "buildid" "123"
 "StateFlags" "%d"
 "InstalledDepots" {
  "123" { "manifest" "987" "BuildID" "999" "BetaKey" "beta" }
 }
 %s
}`, appID, appID, flags, extra)
}
func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestLocalMatchesOnlyItsInstallation(t *testing.T) {
	for _, id := range []int{K1, K2} {
		root, path := steam(t, id)
		body := manifest(id, 4, `"TargetBuildID" "0" "UserConfig" { "language" "russian" }`)
		write(t, path, body)
		for _, dir := range []string{root, filepath.Join(root, "SteamAssets")} {
			got := Local(dir, id)
			if got != (Result{Steam: true, Build: "123", Branch: "public"}) || !strings.Contains(got.Text(), "локально") {
				t.Fatal(got)
			}
		}
		other := filepath.Join(filepath.Dir(root), "sibling")
		if err := os.Mkdir(other, 0755); err != nil {
			t.Fatal(err)
		}
		for _, dir := range []string{"", filepath.Base(root), other, filepath.Dir(root), filepath.Join(root, "extra"), filepath.Join(root, "GameData")} {
			if Local(dir, id).Steam {
				t.Fatalf("accepted unrelated directory %q", dir)
			}
		}
		for _, wrong := range []int{K1 + K2 - id, 99} {
			if Local(root, wrong).Steam {
				t.Fatalf("unexpected app %d", wrong)
			}
		}
		got, err := os.ReadFile(path)
		if err != nil || string(got) != body {
			t.Fatal("manifest changed")
		}
	}
}

func TestInvalidManifest(t *testing.T) {
	root, path := steam(t, K1)
	if Local(root, K1).Steam {
		t.Fatal("missing ACF")
	}
	s := manifest(K1, 4, "")
	for _, body := range []string{
		"", "{}", s + s, s[:len(s)-1], s + " junk", strings.Replace(s, "AppState", "Other", 1),
		strings.Replace(s, "32370", "208580", 1), strings.Replace(s, "Котор", "Other", 1),
		strings.Replace(s, "Котор", "../common/Котор", 1),
		strings.Replace(s, "Котор", `..\\common\\Котор`, 1),
		strings.Replace(s, `"StateFlags"`, `"nested"`, 1),
		manifest(K1, 4, `"buildID" "999"`), manifest(K1, 1, ""), manifest(K1, 2048, ""),
		manifest(K1, 4, strings.Repeat(`"A"{`, 18)+strings.Repeat("}", 18)),
		s + strings.Repeat(" ", 1<<20),
	} {
		write(t, path, body)
		if Local(root, K1).Steam {
			t.Errorf("accepted invalid manifest of %d bytes", len(body))
		}
	}
}

func TestUpdateState(t *testing.T) {
	root, path := steam(t, K2)
	for _, flags := range []int{2, 6, 12, 260, 550, 1024, 1048576, 2097156, 4194308} {
		write(t, path, manifest(K2, flags, `"targetbuildid" "125"`))
		r := Local(root, K2)
		if !r.Pending || r.Target != "125" || !strings.Contains(r.Text(), "обновление") {
			t.Errorf("flags %d: %+v", flags, r)
		}
	}
	// A different local target, a previous schedule or a validation-only flag
	// does not independently confirm that the Steam client has queued a patch.
	for _, flags := range []int{4, 131076, 4096} {
		write(t, path, manifest(K2, flags, `"TargetBuildID" "126" "ScheduledAutoUpdate" "1"`))
		r := Local(root, K2)
		if !r.Steam || r.Pending || r.Different || !strings.Contains(r.Text(), "цель") {
			t.Fatal(r)
		}
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (fn roundTrip) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }
func reply(body string, code int) *http.Response {
	return &http.Response{StatusCode: code, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), ContentLength: -1}
}

const sample = `{"status":"success","data":{"32370":{"common":{"gameid":"32370"},"depots":{"branches":{"public":{"buildid":"124"},"legacy":{"buildid":"888"}}}}}}`

func TestCheckPublicBuildAndPrivacy(t *testing.T) {
	root, path := steam(t, K1)
	write(t, path, manifest(K1, 4, ""))
	for _, tc := range []struct{ value, want string }{
		{`"124"`, "124"}, {"123", "123"}, {"111", "111"},
	} {
		client := roundTrip(func(req *http.Request) (*http.Response, error) {
			if req.Method != "GET" || req.URL.String() != "https://api.steamcmd.net/v1/info/32370" || req.Body != nil || len(req.Header) != 2 || req.Header.Get("Accept") != "application/json" || req.Header.Get("User-Agent") != "Spire-Light-Launcher" {
				t.Fatalf("request contained unexpected data: %+v", req)
			}
			return reply(strings.Replace(sample, `"124"`, tc.value, 1), 200), nil
		})
		r := check(context.Background(), root, K1, client)
		if r.Build != "123" || r.Latest != tc.want || r.Pending || r.Different != (tc.want != "123") || !strings.Contains(r.Text(), "public") {
			t.Fatal(r, r.Text())
		}
	}
}

func TestNoCheckForUnrelatedOrBeta(t *testing.T) {
	root, path := steam(t, K2)
	never := roundTrip(func(*http.Request) (*http.Response, error) { t.Fatal("unexpected network call"); return nil, nil })
	for _, extra := range []string{
		`"UserConfig" {"BetaKey" "legacypc"}`, `"MountedConfig" {"betakey" "legacypc"}`,
		`"UserConfig" {"BetaKey" "public"} "MountedConfig" {"BetaKey" "legacypc"}`,
	} {
		write(t, path, manifest(K2, 4, extra))
		r := check(context.Background(), root, K2, never)
		if r.Branch != "legacypc" || r.Latest != "" || r.Different || !strings.Contains(r.Text(), "ветка") {
			t.Fatal(r)
		}
	}
	if r := check(context.Background(), root, K1, never); r.Steam || !strings.Contains(r.Text(), "не подтверждён") {
		t.Fatal(r)
	}
	write(t, path, strings.Replace(manifest(K2, 4, ""), `"buildid" "123"`, `"buildid" "0"`, 1))
	if r := check(context.Background(), root, K2, never); r.Build != "" || !strings.Contains(r.Text(), "неизвестна") {
		t.Fatal(r)
	}
	write(t, path, manifest(K2, 4, ""))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if Check(ctx, root, K2) != Local(root, K2) {
		t.Fatal("lost local data")
	}
}

func TestFailedRequestsPreserveLocalData(t *testing.T) {
	root, path := steam(t, K1)
	write(t, path, manifest(K1, 6, ""))
	want := Local(root, K1)
	for _, bad := range []string{
		"invalid", "{}", "null", sample + sample, strings.Replace(sample, "success", "error", 1),
		strings.Replace(sample, "public", "private", 1), strings.Replace(sample, "32370", "208580", 1),
		strings.Replace(sample, `"gameid":"32370"`, `"gameid":"208580"`, 1),
		strings.Replace(sample, "124", "0", 1), strings.Replace(sample, "124", "123.4", 1),
		strings.Replace(sample, "124", "999999999999", 1), sample + strings.Repeat(" ", 2<<20),
	} {
		client := roundTrip(func(*http.Request) (*http.Response, error) { return reply(bad, 200), nil })
		if got := check(context.Background(), root, K1, client); got != want {
			t.Errorf("accepted %d bytes: %+v", len(bad), got)
		}
	}
	for _, code := range []int{0, 302, 404, 429, 500} {
		calls := 0
		client := roundTrip(func(req *http.Request) (*http.Response, error) {
			calls++
			if code == 0 {
				return nil, context.DeadlineExceeded
			}
			res := reply(sample, code)
			res.Header.Set("Location", "https://example.invalid/")
			return res, nil
		})
		if got := check(context.Background(), root, K1, client); calls != 1 || got != want {
			t.Fatal(code, calls, got)
		}
	}
}
func TestSteamLinks(t *testing.T) {
	if PropertiesURL(K1) != "steam://gameproperties/32370" || PropertiesURL(K2) != "steam://gameproperties/208580" || PropertiesURL(42) != "" || DownloadsURL != "steam://open/downloads" {
		t.Fatal("unexpected Steam target")
	}
}
func TestRejectManifestLinks(t *testing.T) {
	root, path := steam(t, K1)
	other := filepath.Join(t.TempDir(), "other.acf")
	write(t, other, manifest(K1, 4, ""))
	if err := os.Symlink(other, path); err != nil {
		t.Skip(err)
	}
	if Local(root, K1).Steam {
		t.Fatal("followed link")
	}
}
