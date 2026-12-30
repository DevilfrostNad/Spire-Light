// Package steamcheck reads Steam manifests and optionally compares the installed
// games with public metadata. It never writes to Steam or starts a game.
package steamcheck

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"time"
)

const (
	K1 = 32370
	K2 = 208580
	// DownloadsURL opens Steam's queue. It does not enqueue a game.
	DownloadsURL = "steam://open/downloads"
)

// PropertiesURL opens a game's properties. The user can set automatic updates
// on the Updates tab. Neither changing settings nor verification is requested.
func PropertiesURL(appID int) string {
	switch appID {
	case K1, K2:
		return "steam://gameproperties/" + strconv.Itoa(appID)
	}
	return ""
}

// Result is a snapshot. Missing IDs are empty. Pending reflects Steam's local
// state flags. Different is advisory: public metadata can lag or be rolled back.
type Result struct {
	Steam, Pending, Different bool
	Build, Latest, Branch     string
	Target                    string // Steam's locally recorded target, which can be stale.
}

func (r Result) Text() string {
	if !r.Steam {
		return "Steam не подтверждён"
	}
	label := "Сборка " + r.Build
	if r.Build == "" {
		label = "Сборка неизвестна"
	}
	switch {
	case r.Pending:
		return label + " · обновление в Steam"
	case r.Branch != "public":
		return label + " · своя ветка"
	case r.Latest != "":
		if r.Different {
			return label + " · public " + r.Latest
		}
		return label + " · совпадает с public"
	case r.Target != "" && r.Build != "" && r.Target != r.Build:
		return label + " · цель Steam " + r.Target
	default:
		return label + " · локально"
	}
}

// Check contacts the public SteamCMD mirror for confirmed public-branch games.
// The only request parameter is the fixed app ID. No local branch names,
// account IDs, installations, paths or installed versions are sent.
func Check(ctx context.Context, root string, appID int) Result {
	return check(ctx, root, appID, nil)
}

func check(ctx context.Context, root string, appID int, transport http.RoundTripper) Result {
	r := Local(root, appID)
	if !r.Steam || r.Build == "" || r.Branch != "public" || ctx.Err() != nil {
		return r
	}
	id := strconv.Itoa(appID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.steamcmd.net/v1/info/"+id, nil)
	if err != nil {
		return r
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Spire-Light-Launcher")
	client := http.Client{Timeout: 5 * time.Second, Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return r
	}
	defer res.Body.Close()
	const limit = 2 << 20
	if res.StatusCode != http.StatusOK || res.ContentLength > limit {
		return r
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || len(raw) > limit {
		return r
	}
	r.Latest = publicBuild(raw, id)
	r.Different = r.Latest != "" && r.Latest != r.Build
	return r
}

// https://www.steamcmd.net/ documents v1/info and the status envelope.
// The mirror is a hint only. Steam controls the build it actually installs.
func publicBuild(raw []byte, id string) string {
	var response struct {
		Status string
		Data   map[string]struct {
			AppID  json.Number
			Common struct{ GameID json.Number }
			Depots struct {
				Branches map[string]struct{ BuildID json.Number }
			}
		}
	}
	if json.Unmarshal(raw, &response) != nil || response.Status != "success" {
		return ""
	}
	app, ok := response.Data[id]
	if !ok || (app.AppID != "" && string(app.AppID) != id) || (app.Common.GameID != "" && string(app.Common.GameID) != id) {
		return ""
	}
	return buildID(string(app.Depots.Branches["public"].BuildID))
}

func buildID(s string) string {
	n, err := strconv.ParseUint(s, 10, 32)
	if err != nil || n == 0 || strconv.FormatUint(n, 10) != s {
		return ""
	}
	return s
}
