package compare

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Allow the corner text to fade before capture. The subject and the HUD must
// have disappeared, and the world must still be held at the exact same tick.
const landscapeScript = "wait world; wait 2s; ui photo on; wait 12f; ui photo hide; wait 4500ms; dump framed; screenshot landscape; wait 12f; dump taken; ui photo off; wait 1s; dump resumed; quit"

type photoSample struct {
	Frame int
	Facts struct {
		Sim struct {
			Module, Hash string
			Tick         int
		}
		Pipelines struct{ Failed, Waiting *int }
		Photo     struct {
			On    *bool
			Hide  *bool `json:"hide_own"`
			Speed string
		}
	}
}

func checkLandscape(folder, scene string) ([]byte, error) {
	var first photoSample
	previous := 0
	for i, key := range []string{"framed", "taken", "resumed"} {
		raw, err := read(filepath.Join(folder, key+".json"), 16<<20)
		if err != nil {
			return nil, err
		}
		var s photoSample
		if err := json.Unmarshal(raw, &s); err != nil {
			return nil, err
		}
		sim, p, pipes := s.Facts.Sim, s.Facts.Photo, s.Facts.Pipelines
		held := i < 2
		// Photo mode itself hides the HUD. ui.hud_hidden only reports the
		// independent manual toggle and normally stays false throughout.
		if s.Frame <= previous || sim.Module != scene || sim.Hash == "" || sim.Tick <= 0 ||
			p.On == nil || *p.On != held || p.Hide == nil || *p.Hide != held || held && p.Speed != "Stopped" {
			return nil, errors.New("Не подтверждены локация, фоторежим или скрытие персонажа.")
		}
		// Restoring the HUD may request new pipelines after the photo.
		if held && (pipes.Failed == nil || *pipes.Failed != 0 || pipes.Waiting == nil || *pipes.Waiting != 0) {
			return nil, errors.New("KJK не подтвердил готовность отрисовки до и после снимка.")
		}
		if i == 0 {
			first = s
		}
		if (i == 1 && first.Facts.Sim != sim) || (i == 2 && sim.Tick <= first.Facts.Sim.Tick) {
			return nil, errors.New("Проверка остановки и возобновления игры не пройдена.")
		}
		previous = s.Frame
	}
	data, err := read(filepath.Join(folder, "landscape.png"), 16<<20)
	if err != nil {
		return nil, err
	}
	meta, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || meta.Width != 1280 || meta.Height != 720 {
		return nil, errors.New("Ожидался снимок PNG 1280 × 720.")
	}
	if _, err := png.Decode(bytes.NewReader(data)); err != nil {
		return nil, err
	}
	return data, nil
}

// Landscape preserves the original Dantooine shot.
func Landscape(ctx context.Context, cfg Config) (string, error) {
	return LandscapeAt(ctx, cfg, "danm14aa")
}

// LandscapeAt takes a local shot in one of the tested K1 modules.
// Distribution builds must verify the installed executable first.
func LandscapeAt(ctx context.Context, cfg Config, scene string) (path string, err error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return "", err
	}
	args := []string{"--stage", scene}
	script := landscapeScript
	// Walk stages need an explicit photo pose. KJK takes metres, pitch
	// (positive down), yaw and vertical FOV, unlike the console camera.
	if scene != "danm14aa" {
		pose, ok := map[string]string{
			"manm26aa":   "-10 -30 70 11 180 70",
			"tat_m18aa":  "38.33 364.27 38.87 6 -56 65",
			"korr_m36aa": "55.02 161.27 3.08 -8 60 61",
			"kas_m22aa":  "55.20 50.58 66.32 0 11.25 67",
			"unk_m41aa":  "56 147 25 9 135 75",
			"tar_m02ac":  "188 101 1.65 4 180 57",
		}[scene]
		if !ok {
			return "", errors.New("Выберите доступную локацию для снимка.")
		}
		// Keep scripted conversations from taking the camera on entry.
		args = append(args, "--walk")
		script = strings.Replace(landscapeScript, "wait 2s;", "wait 8s;", 1)
		script = strings.Replace(script, "ui photo on;", "ui photo on "+pose+";", 1)
	}
	args = append(args, "--headless", "--size", size, "--cmds", script)
	out, err := cfg.sceneFolder(scene, "screenshots")
	if err != nil {
		return "", err
	}
	work, err := os.MkdirTemp(out, ".landscape-")
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(work)) }()
	settings, err := cfg.settings()
	if err != nil {
		return "", err
	}
	folder, logs, err := cfg.runScene(ctx, work, settings, false, false, args...)
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		return "", err
	}
	for _, log := range logs {
		if bytes.Contains(log, []byte("The game starts without it.")) || bytes.Contains(log, []byte("its mods are left out")) {
			return "", errors.New("KJK не подтвердил изолированный профиль.")
		}
	}
	data, err := checkLandscape(folder, scene)
	if err != nil {
		return "", err
	}
	stamp := time.Now().UTC().Format("20060102-150405")
	for i := 1; i <= 100; i++ {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		suffix := ""
		if i > 1 {
			suffix = fmt.Sprintf("-%d", i)
		}
		path = filepath.Join(out, "spire-"+stamp+suffix+".png")
		if err := write(path, data); err != nil {
			if errors.Is(err, os.ErrExist) {
				continue
			}
			return "", err
		}
		return path, nil
	}
	return "", errors.New("Не удалось выбрать свободное имя снимка.")
}
