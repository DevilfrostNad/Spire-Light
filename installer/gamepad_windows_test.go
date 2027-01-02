package main

import (
	"maps"
	"testing"
)

func TestPadSettingsStayIndependent(t *testing.T) {
	settings := map[string]string{"pad.sensitivity": "0.37", "pad.deadzone": "0.17", "pad.ads_speed": "1.22", "pad.curve": "user", "pad.lock_on": "LeftThumb", "pad.rumble": "false", "pad.invert": "true", "input.devices": "keys", "game.combat_mode": "ja", "game.controls_preset": "modern", "aim_assist.preset": "custom"}
	before := maps.Clone(settings)
	for i, d := range padDials {
		if d.percent(nil) != d.initial || d.percent(settings) != []int{37, 17, 122}[i] {
			t.Fatalf("dial %s", d.key)
		}
		for _, v := range []string{"NaN", "+Inf", "-Inf", "bad"} {
			if d.percent(map[string]string{d.key: v}) != d.initial {
				t.Fatalf("fallback %s", d.key)
			}
		}
	}
	for _, sw := range padSwitches {
		if sw.on(nil) != sw.defaultOn {
			t.Fatal(sw.key)
		}
	}
	if !padSwitches[0].on(settings) || padSwitches[1].on(settings) || padHint(settings) == padHint(nil) {
		t.Fatal("did not read overrides")
	}
	if _, next := padCurve(settings["pad.curve"]); next != "linear" {
		t.Fatal("unsupported curve")
	}
	if !maps.Equal(settings, before) {
		t.Fatal("opening page wrote settings")
	}
	for i, d := range padDials {
		d.adjust(settings, 1)
		before[d.key] = []string{"0.42", "0.18", "1.27"}[i]
		if !maps.Equal(settings, before) {
			t.Fatalf("unexpected change on %s", d.key)
		}
		values := map[string]string{d.key: "0"}
		d.adjust(values, -1)
		if values[d.key] != "0" {
			t.Fatal(d.key)
		}
		values[d.key] = "1.5"
		d.adjust(values, 1)
		if d.percent(values) != d.limit || values[d.key] != []string{"1", "1", "1.5"}[i] {
			t.Fatalf("%v outside range", values)
		}
	}
	for key, value := range map[string]string{"input.devices": "pad", "pad.deadzone": "1", "pad.ads_speed": "0"} {
		if padHint(map[string]string{key: value}) == padHint(nil) {
			t.Fatalf("no warning for %s", key)
		}
	}
}
