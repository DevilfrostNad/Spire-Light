package discover

import "strings"

// Motion only overrides the renderer. The zero value leaves every KJK
// variable unset, including when an older preferences file is loaded.
type Motion struct {
	Feet                    string `json:",omitempty"`
	FreezeCloth, FreezeSway bool   `json:",omitempty"`
	Speech, Eyelids         bool   `json:",omitempty"`
}

func (m Motion) Environment(env []string) []string {
	switch m.Feet {
	case "collision", "off":
		env = append(env, "KJK_FOOT_PLANT="+m.Feet)
	}
	if m.FreezeCloth {
		env = append(env, "KJK_LOOSE=off")
	}
	if m.FreezeSway {
		env = append(env, "KJK_DANGLY=off")
	}
	if m.Speech {
		env = append(env, "KJK_SPIRE_SPEECH=on")
	}
	if m.Eyelids {
		env = append(env, "KJK_SPIRE_LIDS=on")
	}
	return env
}

func (m Motion) Description() string {
	var parts []string
	switch m.Feet {
	case "collision":
		parts = append(parts, "стопы по сетке проходимости")
	case "off":
		parts = append(parts, "без коррекции стоп")
	}
	if m.FreezeCloth {
		parts = append(parts, "без физики ткани на скелете")
	}
	if m.FreezeSway {
		parts = append(parts, "без колебаний волос, одежды и листвы")
	}
	if m.Speech {
		parts = append(parts, "плавная артикуляция")
	}
	if m.Eyelids {
		parts = append(parts, "усиленное моргание")
	}
	return strings.Join(parts, ", ")
}
