package main

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPhotoHint(t *testing.T) {
	for input, want := range map[string]string{"": "F2", "F2": "F2", "KeyP": "KeyP", "none": "Назначьте", "bad\nline": "Клавиша входа", strings.Repeat("x", 25): "Клавиша входа"} {
		if !strings.Contains(photoHint(input), want) {
			t.Fatalf("binding %q: %s", input, photoHint(input))
		}
	}
}

func TestShutterHint(t *testing.T) {
	for key, want := range map[string]string{"": "PrintScreen", "F11": "F11", "none": "курсор", "bad&name": "курсор", "bad\nline": "курсор"} {
		if !strings.Contains(shutterHint(key, false), want) || !strings.Contains(shutterHint(key, true), "Enter") {
			t.Fatal("shutter hint", key)
		}
	}
}

func TestCameraHintsFollowBindingsAndScaling(t *testing.T) {
	opts := map[string]string{"key.wheel": "KeyF", "key.left_hand": "BracketLeft", "display.msaa": "taa"}
	for _, tc := range []struct{ key, value, want string }{
		{"display.msaa", "taa", "0,5"},
		{"display.msaa", "fsr_native", "TAA"},
		{"display.msaa", "fsr_quality", "TAA"},
		{"display.msaa", "taa_performance", "TAA"},
		{"key.jump", "KeyF", "F занята"},
		{"key.photo_mode", "KeyF", "F занята"},
		{"key.crouch", "Shift+BracketLeft", "освободите"},
		{"key.backward", "BracketRight", "освободите"},
		{"key.forward", "KeyF", "F занята"},
	} {
		old := opts[tc.key]
		opts[tc.key] = tc.value
		_, hint := cameraHints(opts, true)
		if !strings.Contains(hint, tc.want) {
			t.Fatal(tc.value, hint)
		}
		opts[tc.key] = old
	}
	opts["key.forward"] = "Enter"
	if shutter, _ := cameraHints(opts, true); !strings.Contains(shutter, "Enter занят") {
		t.Fatal(shutter)
	}
	if shutter, hint := cameraHints(opts, false); !strings.Contains(shutter, "PrintScreen") || !strings.Contains(hint, "PNG") {
		t.Fatal(shutter, hint)
	}
}

func TestPhotoTarget(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "User", "screenshots")
	if _, err := photoTarget(root, false); !os.IsNotExist(err) {
		t.Fatal("empty folder", err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("folder created while reading")
	}
	testOK(t, os.MkdirAll(dir, 0755))
	p, err := photoTarget(root, false)
	testOK(t, err)
	if p != dir {
		t.Fatal(p)
	}
	testOK(t, os.Mkdir(filepath.Join(dir, "kjk-20300201-110057.png"), 0755))
	for _, name := range []string{"my-picture.png", "kjk-20300201-110057.png.exe", "kjk-20300201-110057-1.png"} {
		testOK(t, os.WriteFile(filepath.Join(dir, name), []byte("ignored"), 0600))
	}
	if _, err = photoTarget(root, true); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	latest := "spire-20261230-110057-10.png"
	for _, name := range []string{"kjk-20261230-110056-21.png", latest, "kjk-20261230-110057-9.png", "kjk-20261230-110057.png"} {
		file, err := os.Create(filepath.Join(dir, name))
		testOK(t, err)
		testOK(t, png.Encode(file, image.NewRGBA(image.Rect(0, 0, 2, 2))))
		testOK(t, file.Close())
	}
	if err := os.Symlink(filepath.Join(dir, latest), filepath.Join(dir, "kjk-20300201-110058.png")); err != nil {
		t.Log("symlink fixture unavailable", err)
	}
	p, err = photoTarget(root, true)
	testOK(t, err)
	if p != filepath.Join(dir, latest) {
		t.Fatal("wrong shot", p)
	}
	testOK(t, os.WriteFile(p, []byte("not a png"), 0600))
	if _, err = photoTarget(root, true); err == nil {
		t.Fatal("accepted invalid header")
	}
}
