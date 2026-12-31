package main

import "strings"

// KJK 0.26.1 uses display.msaa for both the reconstruction method and tier.
// The Spire build ships FSR 3.1. Do not offer DLSS or relabel external AA modes.
var scaleModes = []struct{ value, label string }{
	{"taa", "TAA · Исходное"},
	{"fsr_native", "FSR · Исходное"},
	{"fsr_quality", "FSR · Качество"},
	{"fsr_balanced", "FSR · Баланс"},
	{"fsr_performance", "FSR · Скорость"},
	{"fsr_ultra_performance", "FSR · Макс. скорость"},
}

func selectedScale(aa string) string {
	for _, mode := range scaleModes {
		if mode.value == strings.TrimSpace(aa) {
			return mode.label
		}
	}
	return ""
}
