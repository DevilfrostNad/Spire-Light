package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"time"
)

const releases = "https://github.com/DevilfrostNad/Spire-Light/releases"
const apiLatest = "https://api.github.com/repos/DevilfrostNad/Spire-Light/releases/latest"

var stableTag = regexp.MustCompile(`^v([0-9]{1,6})\.([0-9]{1,6})\.([0-9]{1,6})$`)

type updateNotice struct {
	Tag   string
	Newer bool
}

func releaseInfo(r io.Reader) (updateNotice, error) {
	var answer struct {
		Tag               string `json:"tag_name"`
		Draft, Prerelease bool
		Assets            []struct{ Name, State string }
	}
	err := json.NewDecoder(io.LimitReader(r, 2<<20)).Decode(&answer)
	invalid := fmt.Errorf("Нет доступного стабильного выпуска для Windows x64.")
	v := stableTag.FindStringSubmatch(answer.Tag)
	if err != nil || answer.Draft || answer.Prerelease || v == nil {
		return updateNotice{}, invalid
	}
	want := "Spire-Light-Setup-" + answer.Tag[1:] + "-x64.exe"
	found := false
	for _, a := range answer.Assets {
		if a.Name == want && a.State == "uploaded" {
			found = true
		}
	}
	if !found {
		return updateNotice{}, invalid
	}
	here := stableTag.FindStringSubmatch("v" + version)
	result := updateNotice{Tag: answer.Tag}
	for n := 1; n <= 3; n++ {
		a, _ := strconv.Atoi(v[n])
		b, _ := strconv.Atoi(here[n])
		if a != b {
			result.Newer = a > b
			break
		}
	}
	return result, nil
}

// Only query public release metadata. No logging in, no binaries executed
// or downloaded and no device, mod, or game paths sent to the server.
func checkUpdates(ctx context.Context) (updateNotice, error) {
	c := http.Client{Timeout: 9 * time.Second, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(ctx, "GET", apiLatest, nil)
	if err != nil {
		return updateNotice{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Spire-Light-Launcher")
	resp, err := c.Do(req)
	if err != nil {
		return updateNotice{}, fmt.Errorf("GitHub недоступен. Можно играть без сети.")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return updateNotice{}, fmt.Errorf("GitHub вернул код %d. Повторите позже.", resp.StatusCode)
	}
	return releaseInfo(resp.Body)
}
