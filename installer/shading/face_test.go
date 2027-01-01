package shading

import (
	"bytes"
	"fmt"
	"math"
	"testing"
)

func TestEyeFillInShadow(t *testing.T) {
	src := (Guards{Face: true}).ambientSource()
	for _, line := range []string{
		"let eyes = params.ambient.w == 4.0;",
		"let backlit = 1.0 - smoothstep(0.02, 0.28, cur_luma);",
		"let bounce = select(2.5, eye_gain, eyes) * min(1.0, 0.35 / lift) * backlit;",
		"return lin + fill * max(regular, bounce);",
	} {
		if !bytes.Contains(src, []byte(line)) {
			t.Fatalf("unexpected portrait transfer, missing %q", line)
		}
	}
	_, gain, ok := bytes.Cut(src, []byte("let eye_gain = "))
	var base, extra float64
	if !ok {
		t.Fatal("missing eye gain")
	}
	if _, err := fmt.Sscanf(string(gain), "%f + %f * backlit;", &base, &extra); err != nil {
		t.Fatal(err)
	}

	// Sweep the linear-light response at the portrait cap with neutral tint
	// and full visibility. The added fill must not invert the shadow gradient.
	previous := 0.0
	for i := 0; i <= 350; i++ {
		luma := float64(i) / 1000
		x := min(1.0, max(0.0, (luma-0.02)/0.26))
		backlit := 1 - x*x*(3-2*x)
		bounce := 0.035 * (base + extra*backlit) * backlit
		delta := bounce - 0.035*2*backlit
		if !(luma+bounce >= previous && math.Abs(delta-0.028*backlit*backlit) < 1e-8) {
			t.Fatalf("unexpected shadow response at %g, eye bounce %g, change %g", luma, bounce, delta)
		}
		previous = luma + bounce
	}
}
