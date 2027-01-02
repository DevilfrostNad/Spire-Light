package shading

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"testing"
)

func TestRoomContrastSelection(t *testing.T) {
	var cmd exec.Cmd
	if err := (Guards{Contrast: true}).Attach(&cmd, t.TempDir(), func(os.FileInfo) bool { return false }); err != nil || len(cmd.Env) != 0 {
		t.Fatal("contrast alone must not attach a shader", cmd.Env, err)
	}
	for i := 0; i < 32; i++ {
		g := Guards{Room: i&1 != 0, Metal: i&2 != 0, Face: i&4 != 0, Hair: i&8 != 0, Masked: i&16 != 0}
		previous := g.ambientSource()
		if bytes.Contains(previous, room) {
			t.Fatalf("unexpected contrast fragment for %+v", g)
		}
		g.Contrast = true
		got := g.ambientSource()
		if g.Room {
			bindings := []byte("HAS_LIGHTMAP, OPAQUE_SURFACE, LAMP_TEXELS, PUNCH_THROUGH, ")
			if bytes.Count(got, bindings) != 1 || bytes.Count(got, room) != 1 ||
				bytes.Index(got, room) < bytes.Index(got, []byte("let regular = dark_w * weight;")) {
				t.Fatalf("missing, misplaced or repeated room fragment for %+v", g)
			}
			got = bytes.Replace(got, bindings, nil, 1)
			got = bytes.Replace(got, room, nil, 1)
		}
		if !bytes.Equal(got, previous) {
			t.Fatalf("changed another lighting path for %+v", g)
		}
	}
}

func TestRoomContrastResponse(t *testing.T) {
	for _, line := range []string{
		"ENHANCED_LIGHTING && HAS_LIGHTMAP_TEX && !TRANSPARENT_SURFACE && !HAS_EMISSIVE_MAP",
		"let solid_room = ROOM | HAS_LIGHTMAP | OPAQUE_SURFACE;",
		"let other_surface = PROBED | ENVMAP | LAMP_TEXELS | PUNCH_THROUGH;",
		"(params.flags & (solid_room | other_surface)) == solid_room",
		"params.slot == 0u && all(params.self_illum.rgb == vec3<f32>(0.0))",
		"let added_luma = target_luma * regular;",
		"let share = added_luma / max(cur_luma + added_luma, 1e-5);",
		"return lin + mix(fill * regular, lin * share, response);",
	} {
		if !bytes.Contains(room, []byte(line)) {
			t.Fatalf("missing room shader condition or term %q", line)
		}
	}
	_, line, found := bytes.Cut(room, []byte("let response = "))
	var gain, low, high float64
	if _, err := fmt.Sscanf(string(line), "%f * smoothstep(%f, %f, share);", &gain, &low, &high); !found || err != nil ||
		gain <= 0 || gain > 0.5 || low <= 0 || high <= low || high > 1 {
		t.Fatalf("invalid room contrast curve %g %g %g", gain, low, high)
	}
	smooth := func(lo, hi, x float64) float64 {
		t := min(1.0, max(0.0, (x-lo)/(hi-lo)))
		return t * t * (3 - 2*t)
	}
	// Sweep input luminance, including the guard's transition out of black,
	// at both presets and a dimmer, occluded surface.
	for _, target := range []float64{0.015, 0.035, 0.070} {
		previous := 0.0
		for i := 0; i <= 2500; i++ {
			y := float64(i) / 10000
			weight := smooth(0, 0.012, y)
			added := target * (1 - smooth(0, max(target*3, 0.08), y)) * weight
			share := added / max(y+added, 1e-5)
			result := y + added + gain*smooth(low, high, share)*(y*share-added)
			if result < previous || result < y || result > y+added ||
				(share <= low && result != y+added) || (share >= high && result >= y+added) {
				t.Fatalf("target %g, input %g, original fill %g, output %g", target, y, added, result)
			}
			previous = result
		}
	}
}
