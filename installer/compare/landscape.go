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
		Pipelines struct{ Failed *int }
		Photo     struct {
			On    *bool
			Hide  *bool `json:"hide_own"`
			Speed string
		}
	}
}

func checkLandscape(folder string) ([]byte, error) {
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
		sim, p, f := s.Facts.Sim, s.Facts.Photo, s.Facts.Pipelines.Failed
		held := i < 2
		if s.Frame <= previous || sim.Module != "danm14aa" || sim.Hash == "" || sim.Tick <= 0 || f == nil || *f != 0 ||
			p.On == nil || *p.On != held || p.Hide == nil || *p.Hide != held || held && p.Speed != "Stopped" {
			return nil, errors.New("Не подтверждены фоторежим, скрытие персонажа или отрисовка Дантуина.")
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

// Landscape takes one local Dantooine shot. Distribution builds must
// verify the installed executable before handing it to this function.
func Landscape(ctx context.Context, cfg Config) (path string, err error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return "", err
	}
	out, err := cfg.sceneFolder("danm14aa", "screenshots")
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
	folder, logs, err := cfg.runScene(ctx, work, settings, false, false, "--stage", "danm14aa", "--headless", "--size", size, "--cmds", landscapeScript)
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
	data, err := checkLandscape(folder)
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
