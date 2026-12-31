package benchmark

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestGuardEvidenceFromThisRun(t *testing.T) {
	dir := t.TempDir()
	const marker = "2026-01-01T10:00:00Z  INFO game_render::legacy_blend: Spire Light layer guard active"
	if guardObserved(dir, "") {
		t.Fatal("missing log")
	}
	for line, want := range map[string]bool{
		marker + "\r\n": true, strings.Repeat("x", 70000) + "\n" + marker: true,
		marker + " on request": false, "command: " + marker: false,
		strings.Replace(marker, "legacy_blend", "startup", 1): false,
	} {
		if err := os.WriteFile(filepath.Join(dir, "kjk.log"), []byte(line), 0600); err != nil {
			t.Fatal(err)
		}
		observed := guardObserved(dir, "")
		r := Result{Scene: EndarSpire, GuardTransparency: true, GuardObserved: observed}
		if observed != want || strings.Contains(r.String(), "Движок применил") != want || strings.Contains(r.String(), "не подтвердил") == want {
			t.Fatal(r.String())
		}
	}
}

func TestStrictGuardEvidence(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "папка с пробелами")
	const guard = "2026-01-01T10:00:00Z  INFO game_render::legacy_blend: Spire Light layer guard active"
	shader := "2026-01-01T10:00:00Z  INFO kjk_game::shader_checks: KJK_SHADER_DIR: the shaders it holds are read from " + path
	for log, want := range map[string]bool{
		shader + "\r\n" + guard: true, guard + "\n" + shader: true,
		shader: false, guard: false, shader + "2\n" + guard: false,
		"command: " + shader + "\n" + guard: false,
	} {
		if err := os.WriteFile(filepath.Join(dir, "kjk.log"), []byte(log), 0600); err != nil {
			t.Fatal(err)
		}
		if guardObserved(dir, path) != want {
			t.Fatal("strict layer evidence", log)
		}
	}
}

func TestRayEvidenceFromBothReports(t *testing.T) {
	active := `"ray_structures":{"available":true,"traced":true,"held":false,"frames":60,"instances":3},`
	for _, alt := range []string{
		active, "", strings.Replace(active, `"held":false,`, "", 1), strings.Replace(active, `"held":false`, `"held":null`, 1), strings.Replace(active, `"held":false`, `"held":true`, 1),
		strings.Replace(active, `"available":true`, `"available":false`, 1),
		strings.Replace(active, `"traced":true`, `"traced":false`, 1),
		strings.Replace(active, ":60", ":0", 1), strings.Replace(active, ":3", ":0", 1),
	} {
		for _, first := range []bool{false, true} {
			dir := t.TempDir()
			for name, doc := range map[string]string{"start": before, "end": after} {
				facts := active
				if (name == "start") == first {
					facts = alt
				}
				body := strings.Replace(doc, `"sim":`, facts+`"sim":`, 1)
				if err := os.WriteFile(filepath.Join(dir, name+".json"), []byte(body), 0600); err != nil {
					t.Fatal(err)
				}
			}
			r, err := Dantooine.readResult(dir)
			if err != nil || r.RaysActive != (alt == active) {
				t.Fatal(r, err, first, alt)
			}
			r.RaysRequested = true
			if strings.Contains(r.String(), "Трассировка лучей активна") != (alt == active) {
				t.Fatal(r.String())
			}
		}
	}
}

func TestEffectsSeparateFromRayEvidence(t *testing.T) {
	opts := map[string]string{"display.rt_direct": "auto", "display.rt_gi": "true", "display.rt_reflections": "true", "display.ssr": "off"}
	r := Result{Scene: EndarSpire, RaysRequested: true, RayOptions: rayOptions(opts)}
	if strings.Contains(r.String(), "Трассировка лучей активна") || !strings.Contains(r.String(), "нужно включить SSR") {
		t.Fatal(r.String())
	}
	opts["display.ssr"] = "full"
	opts["display.rt_direct"] = "all"
	r.RayOptions = rayOptions(opts)
	r.RaysActive = true
	if r.RayOptions != "прямой свет (все), непрямой свет, отражения" || !strings.Contains(r.String(), "Тест не проверяет каждый эффект отдельно") {
		t.Fatal(r.String())
	}
	r.RaysRequested = false
	if strings.Contains(r.String(), "Выбранные эффекты RT") || rayOptions(nil) != "" {
		t.Fatal(r.String())
	}
}

func TestEdgeEnvironmentInBenchmark(t *testing.T) {
	t.Setenv("KJK_SPIRE_SSR_EDGES", "stale")
	var c Config
	c.Edges.Contact = true
	c.GuardTransparency = true
	t.Setenv("KJK_SPIRE_LAYER_GUARD", "stale")
	c.Motion.Feet = "off"
	c.Motion.FreezeCloth = true
	env := c.environment("work")
	if !slices.Contains(env, "KJK_SPIRE_LAYER_GUARD=on") || slices.Contains(env, "KJK_SPIRE_LAYER_GUARD=stale") {
		t.Fatal("benchmark guard")
	}
	c.MergeTransparency = true
	if !slices.Contains(c.environment("work"), "KJK_SPIRE_LAYER_GUARD=off") {
		t.Fatal("merged guard")
	}
	if !slices.Contains(env, "KJK_FOOT_PLANT=off") || !slices.Contains(env, "KJK_LOOSE=off") {
		t.Fatal("mismatched benchmark motion settings")
	}
	if !slices.Contains(env, "KJK_SPIRE_SSR_EDGES=off") || !slices.Contains(env, "KJK_SPIRE_CONTACT_EDGES=on") || slices.Contains(env, "KJK_SPIRE_SSR_EDGES=stale") {
		t.Fatal("mismatched benchmark filters")
	}
}
