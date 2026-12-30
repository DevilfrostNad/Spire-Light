package benchmark

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestRayEvidenceFromBothReports(t *testing.T) {
	active := `"ray_structures":{"available":true,"traced":true,"held":false,"frames":60,"instances":3},`
	for _, alt := range []string{
		active, "", strings.Replace(active, `"held":false`, `"held":true`, 1),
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

func TestEdgeEnvironmentInBenchmark(t *testing.T) {
	t.Setenv("KJK_SPIRE_SSR_EDGES", "stale")
	var c Config
	c.Edges.Contact = true
	c.Motion.Feet = "off"
	c.Motion.FreezeCloth = true
	env := c.environment("work")
	if !slices.Contains(env, "KJK_FOOT_PLANT=off") || !slices.Contains(env, "KJK_LOOSE=off") {
		t.Fatal("mismatched benchmark motion settings")
	}
	if !slices.Contains(env, "KJK_SPIRE_SSR_EDGES=off") || !slices.Contains(env, "KJK_SPIRE_CONTACT_EDGES=on") || slices.Contains(env, "KJK_SPIRE_SSR_EDGES=stale") {
		t.Fatal("mismatched benchmark filters")
	}
}
