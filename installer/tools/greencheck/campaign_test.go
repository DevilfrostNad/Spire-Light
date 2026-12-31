package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckedCampaign(t *testing.T) {
	root := t.TempDir()
	img := image.NewRGBA(image.Rect(0, 0, 1280, 720))
	for x := 192; x < 200; x++ {
		img.SetRGBA(x, 32, color.RGBA{0, 255, 0, 255})
		img.SetRGBA(x, 33, color.RGBA{255, 0, 255, 255})
	}
	var data bytes.Buffer
	if err := png.Encode(&data, img); err != nil {
		t.Fatal(err)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(data.Bytes()))
	var rows []checkedLoad
	for i := 1; i <= 19; i++ {
		for _, mode := range []string{"classic", "ja"} {
			retry := i == 1 && mode == "classic"
			name := fmt.Sprintf("stage-base-%s-%02d", mode, i)
			if retry {
				name = "retry-" + name
			}
			dir := filepath.Join(root, name)
			if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "scene.png"), data.Bytes(), 0600); err != nil {
				t.Fatal(err)
			}
			rows = append(rows, checkedLoad{fmt.Sprintf("k1-%02d", i), mode, retry, digest})
		}
	}
	write := func(in []checkedLoad) {
		b, err := json.Marshal(in)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "checked-loads.json"), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(rows)
	got, err := campaignFrames(root)
	if err != nil || len(got) != 38 || got[0].name != "retry-stage-base-classic-01" ||
		got[37].name != "stage-base-ja-19" || got[0].green != 8 || got[0].paired != 8 || !got[0].review(250, 8) {
		t.Fatal(got, err)
	}
	write(rows[:37])
	if _, err := campaignFrames(root); err == nil {
		t.Fatal("accepted incomplete campaign")
	}
	first := rows[0]
	for _, bad := range []checkedLoad{
		rows[1],
		{"../", first.Mode, true, digest},
		{first.Slot, first.Mode, false, digest},
		{first.Slot, first.Mode, true, strings.Repeat("0", 64)},
	} {
		rows[0] = bad
		write(rows)
		if _, err := campaignFrames(root); err == nil {
			t.Fatal("accepted", bad)
		}
	}
}
