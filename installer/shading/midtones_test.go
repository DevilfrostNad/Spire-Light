package shading

import (
	"bytes"
	"math"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestRoomMidtonesSelection(t *testing.T) {
	for _, contrast := range []bool{false, true} {
		var cmd exec.Cmd
		g := Guards{Contrast: contrast, Midtones: true}
		if err := g.Attach(&cmd, t.TempDir(), func(os.FileInfo) bool { return false }); err != nil || len(cmd.Env) != 0 {
			t.Fatal("midtones without room lighting attached a shader", cmd.Env, err)
		}
	}
	for i := 0; i < 64; i++ {
		g := Guards{Room: i&1 != 0, Contrast: i&2 != 0, Metal: i&4 != 0, Face: i&8 != 0, Hair: i&16 != 0, Masked: i&32 != 0}
		previous := g.ambientSource()
		if bytes.Contains(previous, midtones) {
			t.Fatalf("unexpected midtones fragment for %+v", g)
		}
		g.Midtones = true
		got := g.ambientSource()
		if g.Room && g.Contrast {
			if bytes.Count(got, midtones) != 1 || bytes.Contains(got, room) {
				t.Fatalf("expected just the alternate room fragment for %+v", g)
			}
			got = bytes.Replace(got, midtones, room, 1)
		}
		if !bytes.Equal(got, previous) {
			t.Fatalf("changed another lighting path for %+v", g)
		}
	}
}

func TestRoomMidtonesResponse(t *testing.T) {
	// Match the exact contrast path, including the surface exclusions.
	code := func(src []byte) string {
		var lines []string
		for _, line := range strings.Split(string(src), "\n") {
			if !strings.HasPrefix(strings.TrimSpace(line), "//") {
				lines = append(lines, line)
			}
		}
		return strings.Join(lines, "\n")
	}
	want := strings.Replace(code(room), "        let added_luma", `        let toe = 1.0 - sqrt(clamp(cur_luma / 0.075, 0.0, 1.0));
        let bounce = min(lift * 10.0, 3.5) * toe * toe;
        let added_luma`, 1)
	want = strings.Replace(want, "lin * share, response);", "lin * share, response) + lin * bounce;", 1)
	if code(midtones) != want || !strings.Contains(want, "let response = 0.40 * smoothstep(0.25, 0.75, share);") {
		t.Fatal("room shader differs from the tested luminance curve")
	}

	smooth := func(lo, hi, x float32) float32 {
		t := min(1, max(0, (x-lo)/(hi-lo)))
		return t * t * (3 - 2*t)
	}
	// A larger bounce can reverse the gradient near 0.042 at 70% lift.
	for _, lift := range []float32{0.35, 0.70} {
		for j := 10; j <= 80; j++ {
			target := float32(j) / 1000
			var previous float32
			for i := 0; i <= 2500; i++ {
				y := float32(i) / 10000
				regular := (1 - smooth(0, max(3*target, 0.08), y)) * smooth(0, 0.012, y)
				added := target * regular
				share := added / max(y+added, 1e-5)
				response := 0.40 * smooth(0.25, 0.75, share)
				base := y + (added*(1-response) + y*share*response)
				toe := 1 - float32(math.Sqrt(float64(min(1, y/0.075))))
				bounce := min(lift*10, 3.5) * toe * toe
				got := base + y*bounce
				if !(got >= previous) || (y == 0 && got != 0) || (y >= 0.075 && got != base) ||
					(y > 0 && y < 0.075 && got <= base) {
					t.Fatalf("lift %g target %g input %g base %g previous %g output %g", lift, target, y, base, previous, got)
				}
				previous = got
			}
		}
	}
}
