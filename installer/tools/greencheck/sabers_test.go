package main

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"strings"
	"testing"
)

func TestBladeProjection(t *testing.T) {
	size := image.Pt(1280, 720)
	origin := []float64{93.25, 146.35, 5.41}
	p, err := project(origin, size)
	if err != nil || p != image.Pt(640, 283) {
		t.Fatal(p, err)
	}
	for _, bad := range [][]float64{{}, {0, 0, 0}, {93.25, 1, 5.41}} {
		if _, err := project(bad, size); err == nil {
			t.Error(bad)
		}
	}
	img := image.NewRGBA(image.Rectangle{Max: size})
	bladeLine := []blade{{origin, []float64{93.25, 145.35, 5.41}}}
	for x := 640; x < 770; x++ {
		img.Set(x, 282, color.RGBA{255, 0, 0, 255})
		img.Set(x, 283, color.RGBA{255, 255, 255, 255})
		img.Set(x, 284, color.RGBA{0, 0, 255, 0})
	}
	hits, err := bladeSamples(img, bladeLine)
	if err != nil || hits != [3]string{"9", "9", "0"} {
		t.Fatal(hits, err)
	}
	hits, err = bladeSamples(image.NewRGBA(img.Bounds()), bladeLine)
	if err != nil || hits != [3]string{"0", "0", "0"} {
		t.Fatal(hits, err)
	}
	if _, err := bladeSamples(img, []blade{{origin, origin}}); err == nil {
		t.Error("empty segment")
	}
}

func TestStrikePartiallyVisible(t *testing.T) {
	bounds := image.Rect(20, 30, 1300, 750)
	img := image.NewRGBA(bounds)
	// The projected hilt is at x=640, and the tip projects beyond x=1280.
	// The first five of nine interior points are still in frame.
	for x := bounds.Min.X; x < bounds.Max.X; x++ {
		img.Set(x, bounds.Min.Y+283, color.RGBA{255, 255, 255, 255})
		img.Set(x, bounds.Min.Y+284, color.RGBA{0, 0, 255, 255})
	}
	ends := []blade{{[]float64{93.25, 146.35, 5.41}, []float64{93.25, 136.35, 5.41}},
		{[]float64{84, 145, 5.41}, []float64{85, 145, 5.41}}}
	if got := strings.Join(strikeSamples(img, ends), ","); got != "5,5,0,5" {
		t.Fatal(got)
	}
	if got := strings.Join(strikeSamples(image.NewRGBA(bounds), ends), ","); got != "5,0,0,0" {
		t.Fatal(got)
	}
}

func TestSparkCommand(t *testing.T) {
	s, err := commands("sparks")
	if err != nil || !strings.HasPrefix(s, saberSetup+"tick 1820; wait 4s; tick 1890; dump s1; screenshot s1; ") || strings.Count(s, "screenshot ") != 31 || !strings.HasSuffix(s, "tick 1980; dump s31; screenshot s31; dump last; quit") {
		t.Fatal(s, err)
	}
	dir := t.TempDir()
	manifest, err := json.Marshal(map[string]any{"headless": true, "script": s})
	if err != nil {
		t.Fatal(err)
	}
	put(t, dir, "manifest.json", manifest)
	if saberManifest(dir, s) != nil || saberManifest(dir, saberScript) == nil {
		t.Fatal("mixed recipes")
	}
}

func TestFightState(t *testing.T) {
	script, err := commands("sabers")
	if err != nil || strings.Contains(script, "save") || strings.Count(script, "arena spawn") != 3 || strings.Count(script, "screenshot") != 4 || !strings.HasSuffix(script, "tick run; wait 8s; dump last; screenshot last; quit") {
		t.Fatal(script, err)
	}
	sample := fmt.Sprintf(`{"facts":{"sim":{"module":"tat_m17aa","tick":780,"hash":"%s"},
 "duel":{"rules":"ja"},"rtwp":{"me":{"sim_in_combat":true,"weapon":{"drawn":true,"saber_lit":true,"shown":["w_lghtsbr_001"]}}},
 "pipelines":{"total":25,"failed":0,"waiting":0},
 "level_particles":[{"effects":"high","samples":1,"quads":5,"half_res_particles":0,"view_pixels":921600}],
 "spire_volumetrics":{"active":true,"enabled":true,"quality":"high","blades":3},
 "blade_ends":[{"hilt":[1,2,3],"tip":[1,2,4]},{"hilt":[1,2,3],"tip":[1,1,3]},{"hilt":[3,2,3],"tip":[2,2,3]}]}}`, strings.Repeat("a", 64))
	check := func(body string) error {
		var d timingDump
		if err := json.Unmarshal([]byte(body), &d); err != nil {
			t.Fatal(err)
		}
		return checkSaber(d, "sabers")
	}
	if err := check(sample); err != nil {
		t.Fatal(err)
	}
	inactive := strings.Replace(sample, `"active":true,"enabled":true`, `"active":false,"enabled":false`, 1)
	var alternate timingDump
	if err := json.Unmarshal([]byte(inactive), &alternate); err != nil {
		t.Fatal(err)
	}
	if checkSaber(alternate, "sparks") != nil || checkSaber(alternate, "sabers") == nil {
		t.Fatal("unexpected lighting policy")
	}
	msaa, err := commands("sabers-msaa")
	if err != nil || msaa != script || checkSaber(alternate, "sabers-msaa") == nil {
		t.Fatal("single sample was accepted as MSAA or the scenario changed")
	}
	two, err := commands("sabers-msaa2")
	if err != nil || two != script || checkSaber(alternate, "sabers-msaa2") == nil {
		t.Fatal("wrong 2x sample count or scene")
	}
	alternate.Facts.Particles[0].Samples = 2
	if checkSaber(alternate, "sabers-msaa2") != nil || checkSaber(alternate, "sabers-msaa") == nil {
		t.Fatal("MSAA 2x should be distinct from 4x")
	}
	*alternate.Facts.Light.Active = true
	if checkSaber(alternate, "sabers-msaa2") == nil {
		t.Fatal("unexpected active lighting")
	}
	*alternate.Facts.Light.Active = false
	alternate.Facts.Particles[0].Samples = 4
	if checkSaber(alternate, "sabers-msaa2") == nil {
		t.Fatal("MSAA 4x accepted as 2x")
	}
	if err := checkSaber(alternate, "sabers-msaa"); err != nil {
		t.Fatal(err)
	}
	for _, row := range [][2]string{
		{"active", "other"}, {"enabled", "other"},
		{`"active":false`, `"active":true`}, {`"enabled":false`, `"enabled":true`},
		{`"quality":"high"`, `"quality":"off"`}, {`"samples":4`, `"samples":2`},
	} {
		var bad timingDump
		body := strings.Replace(inactive, `"samples":1`, `"samples":4`, 1)
		if err := json.Unmarshal([]byte(strings.Replace(body, row[0], row[1], 1)), &bad); err != nil {
			t.Fatal(err)
		}
		if checkSaber(bad, "sabers-msaa") == nil {
			t.Error(row)
		}
	}
	alternate.Facts.Light.Quality = ""
	if checkSaber(alternate, "sparks") == nil {
		t.Fatal("missing volumetric status")
	}
	for _, row := range [][2]string{{"tat_m17aa", "end_m01aa"}, {"ja", "classic"}, {"true", "false"}, {"saber_lit", "other"}, {"w_lghtsbr_001", "w_shortswrd_001"}, {`"blades":3`, `"blades":2`}, {"hilt", "missing"}, {`"waiting":0`, `"waiting":1`}, {"failed", "other"}, {"high", "low"}, {"half_res_particles", "missing"}} {
		if check(strings.Replace(sample, row[0], row[1], 1)) == nil {
			t.Error(row)
		}
	}
}
