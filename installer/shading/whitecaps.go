package shading

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"errors"
	"fmt"
	"slices"
)

//go:embed whitecaps.inc.wesl
var whitecaps []byte

// Both switches share one water shader. Keep its MIT notice and the original
// depth, reflection and time controls in every variant.
func (g Guards) waterSource() ([]byte, error) {
	if !g.Whitecaps {
		return water, nil
	}
	body := water
	want := "2af14206cb6bb3aa234dc1d5a3aad6b87bccf27c838a6474239b341c40ca15a7"
	if !g.Water {
		// Restore KJK's unfiltered transmitted light, leaving the rest of
		// the refraction expression untouched.
		before, guard, start := bytes.Cut(body, []byte("            // Bound bright background foam"))
		_, after, end := bytes.Cut(guard, []byte("            refr_body = transmitted"))
		if !start || !end {
			return nil, errors.New("Не удалось восстановить исходное преломление воды KJK.")
		}
		body = slices.Concat(before, []byte("            refr_body = under_lin"), after)
		want = "0b46df57c2e600630ca24d363565f90d867c36270f83450a8affd3e036f927ef"
	}
	// Insert at the end of the opaque ocean's valid shoreline field.
	anchor := []byte("        }\n    }\n\n    if !is_opaque_water && waterfall_t > 0.001 {")
	body = bytes.Replace(body, anchor, slices.Concat(whitecaps, anchor), 1)
	if fmt.Sprintf("%x", sha256.Sum256(body)) != want {
		return nil, errors.New("Шейдер пены на волнах отличается от ожидаемого.")
	}
	return body, nil
}
