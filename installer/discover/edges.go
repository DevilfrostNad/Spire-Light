package discover

// EdgeFilters are per-process shader choices. Neither the KJK settings nor
// the game directories need to change when a filter is switched off.
type EdgeFilters struct {
	SSR, Contact bool
}

func (e EdgeFilters) Environment(env []string) []string {
	value := func(on bool) string {
		if on {
			return "on"
		}
		return "off"
	}
	return append(env, "KJK_SPIRE_SSR_EDGES="+value(e.SSR), "KJK_SPIRE_CONTACT_EDGES="+value(e.Contact))
}

func (e EdgeFilters) Description() string {
	switch {
	case e.SSR && e.Contact:
		return "отражения и тени"
	case e.SSR:
		return "отражения"
	case e.Contact:
		return "тени"
	}
	return ""
}
