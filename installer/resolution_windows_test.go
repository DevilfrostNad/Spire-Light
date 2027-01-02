package main

import (
	"maps"
	"slices"
	"testing"
	"unsafe"
)

func TestResolutionWindowsModes(t *testing.T) {
	var mode displayModeW
	if unsafe.Sizeof(mode) != 220 || unsafe.Offsetof(mode.size) != 68 || unsafe.Offsetof(mode.width) != 172 {
		t.Fatal("DEVMODEW layout")
	}
	screen, available := displayModes()
	if available == nil {
		t.Skip("no Windows display in this session")
	}
	options := resolutionChoices(screen, available)
	t.Logf("primary display %s, %d driver sizes, choices %v", screen.size(), len(available), options)
	if len(options) < 2 || options[1].size != "" || options[1].mode != "borderless" {
		t.Fatal("missing desktop resolution", options)
	}
}

func TestResolutionFitsKJKAndWindows(t *testing.T) {
	available := map[displayPixels]bool{
		{3840, 2160}: true, {3440, 1440}: true, {2560, 1080}: true, {1920, 1080}: true,
		{2000, 1000}: true, {1280, 720}: true,
	}
	for _, tc := range []struct {
		screen displayPixels
		want   []string
	}{
		{displayPixels{1920, 1080}, []string{"1280x720"}},
		{displayPixels{2560, 1440}, []string{"2560x1080", "1920x1080", "1280x720"}},
		{displayPixels{3440, 1440}, []string{"2560x1080", "1920x1080", "1280x720"}},
		{displayPixels{3840, 2160}, []string{"3440x1440", "2560x1080", "1920x1080", "1280x720"}},
		{displayPixels{5120, 2880}, []string{"3840x2160", "3440x1440", "2560x1080", "1920x1080", "1280x720"}},
	} {
		options := resolutionChoices(tc.screen, available)
		want := []resolutionChoice{{"window", ""}, {"borderless", ""}}
		for _, size := range tc.want {
			want = append(want, resolutionChoice{"window", size})
		}
		if !slices.Equal(options, want) {
			t.Errorf("%v got %v, want %v", tc.screen, options, want)
		}
	}
	if got := resolutionChoices(displayPixels{}, available); !slices.Equal(got, []resolutionChoice{{"window", ""}}) {
		t.Fatal(got)
	}
}

func TestResolutionUnknownAndCancelled(t *testing.T) {
	full := displayPixels{3840, 2160}
	options := resolutionChoices(full, map[displayPixels]bool{{3440, 1440}: true})
	if options[1].label(full) != "Без рамки · 3840×2160" || options[2].label(full) != "Окно · 3440×1440" {
		t.Fatal(options)
	}
	for _, original := range []resolutionChoice{{"external", ""}, {"window", "1410x870"}, {"fullscreen", "1920x1080"}} {
		s := session{settings: map[string]string{"display.mode": original.mode, "display.size": original.size}}
		before := maps.Clone(s.settings)
		current := slices.Index(options, s.resolution())
		asks := 0
		decline := func(c resolutionChoice) bool { asks++; return false }
		for _, id := range []uintptr{0, 4, 2} {
			if _, ok := pickedResolution(options, current, id, decline); ok {
				t.Fatal("replaced a custom mode")
			}
		}
		if asks != 1 || !maps.Equal(before, s.settings) {
			t.Fatal("cancelled or invalid selection", asks, s.settings)
		}
	}
}

func TestResolutionForBenchmark(t *testing.T) {
	screen := displayPixels{3840, 2160}
	for choice, want := range map[resolutionChoice]string{
		{"window", ""}:              "",
		{"borderless", ""}:          "3840x2160",
		{"window", "3440x1440"}:     "3440x1440",
		{"borderless", "1920x1080"}: "1920x1080",
	} {
		if got := choice.measuredSize(screen); got != want || choice.measuredSize(displayPixels{}) != choice.size {
			t.Fatal(choice, got)
		}
	}
}

func TestResolutionSavedForKJK(t *testing.T) {
	setup, opts := testInstaller(t)
	base := installTest(t, setup, opts)
	s, err := loadSession(setup.root, base)
	testOK(t, err)
	want := maps.Clone(s.settings)
	options := resolutionChoices(displayPixels{3840, 2160}, map[displayPixels]bool{{3440, 1440}: true})
	if s.resolution() != options[0] || !maps.Equal(want, s.settings) {
		t.Fatal("expected KJK defaults", s.resolution())
	}
	for _, id := range []uintptr{3, 2, 1} {
		current := slices.Index(options, s.resolution())
		choice, ok := pickedResolution(options, current, id, func(resolutionChoice) bool {
			t.Fatal("unexpected confirmation")
			return false
		})
		if !ok {
			t.Fatal("missing choice", id)
		}
		choice.apply(&s)
		want["display.mode"], want["display.size"] = options[id-1].mode, options[id-1].size
		testOK(t, s.store(""))
		s, err = loadSession(setup.root, base)
		testOK(t, err)
		if !maps.Equal(s.settings, want) || s.resolution() != choice {
			t.Fatal("incorrect display settings or changed preset", s.resolution())
		}
	}
}
