package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
)

// Use the frames accepted by check_loads.py. A warm-up retry has its own directory.
// Never interpret a field from the JSON report as a path.
type checkedLoad struct {
	Slot    string `json:"slot"`
	Mode    string `json:"mode"`
	Retried bool   `json:"retried"`
	Hash    string `json:"frame_sha256"`
}

func readCampaignFile(path string, limit int64) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > limit {
		return nil, fmt.Errorf("invalid campaign file: %s", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) != info.Size() {
		return nil, errors.New("campaign file size changed")
	}
	return data, nil
}

func scanLoad(root, name, hash string) (result, error) {
	dir := filepath.Join(root, name)
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return result{}, errors.New("missing or linked capture directory")
	}
	data, err := readCampaignFile(filepath.Join(dir, "scene.png"), 16<<20)
	if err != nil {
		return result{}, err
	}
	if fmt.Sprintf("%x", sha256.Sum256(data)) != hash {
		return result{}, errors.New("frame differs from checked-loads.json")
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width != 1280 || cfg.Height != 720 {
		return result{}, errors.New("expected a 1280x720 PNG from the campaign test")
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return result{}, err
	}
	pixels, ok := img.(image.RGBA64Image)
	if !ok {
		return result{}, fmt.Errorf("unsupported PNG type %T", img)
	}
	out := scan(pixels)
	out.name = name
	return out, nil
}

func campaignFrames(root string) ([]result, error) {
	data, err := readCampaignFile(filepath.Join(root, "checked-loads.json"), 1<<20)
	if err != nil {
		return nil, err
	}
	var rows []checkedLoad
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, err
	}
	if len(rows) != 38 {
		return nil, errors.New("expected 19 campaign slots in both modes")
	}
	var frames []result
	for i, row := range rows {
		mode := [2]string{"classic", "ja"}[i%2]
		number := i/2 + 1
		if row.Slot != fmt.Sprintf("k1-%02d", number) || row.Mode != mode {
			return nil, fmt.Errorf("unexpected slot or mode at row %d", i+1)
		}
		name := fmt.Sprintf("stage-base-%s-%02d", mode, number)
		if row.Retried {
			name = "retry-" + name
		}
		frame, err := scanLoad(root, name, row.Hash)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		frames = append(frames, frame)
	}
	return frames, nil
}
