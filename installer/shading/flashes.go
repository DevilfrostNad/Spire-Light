package shading

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"errors"
	"fmt"
)

const lightingName = "lighting.wesl"

// Unmodified KJK 5a13aa7. See lighting.LICENSE.txt for the MIT notice.
//
//go:embed lighting.wesl
var lighting []byte

//go:embed soften.inc.wesl
var soften []byte

// Match the in-game variant from experimental/flashes. Keep the scene HDR
// term, the upscaler's reactive mask and the layer guard shader untouched.
func flashSource() ([]byte, error) {
	body := bytes.Replace(lighting, []byte("+ accum,"), []byte("+ spire_soft_flash(accum, trans),"), 1)
	body = append(append(body, '\n'), soften...)
	if fmt.Sprintf("%x", sha256.Sum256(body)) != "01c34da7360c3548f219d90fcd1fab206437f0784d947ba38818909f2340c9a1" {
		return nil, errors.New("Шейдер вспышек отличается от проверенного в игре варианта.")
	}
	return body, nil
}
