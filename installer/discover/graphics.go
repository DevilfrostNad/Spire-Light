package discover

import (
	"regexp"
	"strings"
)

// BlendEnv controls KJK's optional regrouping of transparent draw calls.
// Keep the original order by default. This operates independently of
// particle resolution and is read once per process, not from settings.json.
func BlendEnv(merge bool) string {
	if merge {
		return "KJK_LEGACY_BLEND_MERGE=1"
	}
	return "KJK_LEGACY_BLEND_MERGE=0"
}

// GuardEnv is separate from the merge flag so a parent process cannot
// enable the experimental path on an older profile.
func GuardEnv(merge, guard bool) string {
	if !merge && guard {
		return "KJK_SPIRE_LAYER_GUARD=on"
	}
	return "KJK_SPIRE_LAYER_GUARD=off"
}

// GPU recommends a starting point by model name. This is intentionally a
// conservative hint. It does not measure frame rate, VRAM or thermal limits.
func GPU() (name string, preset string) {
	name = strings.TrimSpace(primaryGPU())
	return name, recommend(name)
}

var faster = regexp.MustCompile(`\b(rtx\s*(30[89]|[45]0[789])0|rx\s*([67][89]00|9070))\b`)

func recommend(name string) string {
	name = strings.ToLower(name)
	if faster.MatchString(name) && !strings.Contains(name, "laptop") {
		return "high"
	}
	for _, mark := range []string{"intel(r) hd", "intel hd", "uhd graphics", "iris", "vega", "radeon(tm) graphics", "gt 1030", "gtx 1050", "basic display"} {
		if strings.Contains(name, mark) {
			return "lite"
		}
	}
	return "balanced"
}

// Settings returns a fresh map to merge into the private settings.json.
// v0.26.1 deserializes a flat string-to-string map. Revision 1 prevents
// the old defaults migration from dropping full SSR and high volumetrics.
// All three presets keep Spire's water, fog and PBR paths active.
func Settings(preset string) map[string]string {
	values := map[string]string{
		"display.revision":             "1",
		"display.preset":               "custom",
		"display.lighting":             "enhanced",
		"display.msaa":                 "taa",
		"display.pbr":                  "true",
		"display.water":                "enhanced",
		"display.grass":                "true",
		"display.ssr":                  "half",
		"display.ssr_strength":         "1.00",
		"display.volumetrics":          "low",
		"display.volumetrics_strength": "1.00",
		"display.shadows":              "high",
		"display.contact_shadows":      "true",
		"display.ambient_occlusion":    "medium",
		"display.effects":              "high",
		"display.soft_particles":       "true",
		"display.anisotropy":           "16",
		"display.cloth":                "medium",
		"display.rt_direct":            "off",
		"display.rt_reflections":       "false",
		"display.rt_gi":                "false",
		"display.frame_gen":            "off",
	}
	switch preset {
	case "lite":
		values["display.shadows"] = "low"
		values["display.contact_shadows"] = "false"
		values["display.ambient_occlusion"] = "off"
		values["display.effects"] = "low"
		values["display.soft_particles"] = "false"
		values["display.anisotropy"] = "8"
		values["display.cloth"] = "low"
	case "high":
		values["display.ssr"] = "full"
		values["display.volumetrics"] = "high"
		values["display.ambient_occlusion"] = "high"
		values["display.cloth"] = "high"
	}
	return values
}
