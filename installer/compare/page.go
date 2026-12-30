package compare

import (
	_ "embed"
	"encoding/base64"
	"strings"
)

//go:embed portrait.html
var template string

// Only static labels and newly encoded, base64 PNGs reach the page.
func page(before, after []byte, pack, geometry, smoothed bool) []byte {
	var changes []string
	if pack {
		changes = append(changes, "Комплект персонажей")
	}
	if smoothed {
		changes = append(changes, "Сглаживание модели")
	} else if geometry {
		changes = append(changes, "Сглаживание не подтверждено")
	}
	return []byte(strings.NewReplacer(
		"{{before}}", base64.StdEncoding.EncodeToString(before),
		"{{after}}", base64.StdEncoding.EncodeToString(after),
		"{{changes}}", strings.Join(changes, " · ")).Replace(template))
}
