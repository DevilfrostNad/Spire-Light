package main

import (
	"fmt"
	"strings"
)

// commands only prints a KJK --cmds argument. Never run the game, load a
// save, or change any settings from the analyser.
func commands(scene string) (string, error) {
	var camera string
	switch scene {
	case "cabin":
		return cabinScript(), nil
	case "smoke":
		return smokeScript(), nil
	case "sparks":
		return sparkScript(), nil
	case "sabers", "sabers-msaa", "sabers-msaa2":
		return saberScript, nil
	case "corridor":
		return "wait world; tick 375; anim 3; wait 30f; " +
			"camera 16.58 22.20 0.06 241 -7 42; wait 32f; screenshot uniform; dump detail; " +
			"camera 44.6 30.45 0.2 73.75 -9 36; wait 42f; screenshot sith; " +
			"camera 43.68 31.52 0.04 32 -4 33; wait 36f; screenshot rifle; " +
			"camera 30.42 142.45 1.24 109 -5 53; wait 36f; screenshot sword; " +
			"camera 21.35 20.25 0.08 13 -4 38; wait 36f; screenshot trask; dump corridor; " +
			"wait 6f; screenshot plus6; wait 12f; screenshot plus18; wait 24f; screenshot plus42; quit", nil
	case "pan":
		camera = "camera 33.65 156.3 1.53 73 -4 75; wait 36f; dump ready; path bridge.path; "
	case "fixed":
		camera = "camera 34.95 159.05 1.57 100 -1 74; wait 36f; dump ready; "
	default:
		return "", fmt.Errorf("unknown scene %q", scene)
	}
	var b strings.Builder
	capture := func(prefix string, n, ms int) {
		for i := 1; i <= n; i++ {
			fmt.Fprintf(&b, "wait %dms; screenshot %s%02d; ", ms, prefix, i)
			if i%6 == 1 || i == n {
				fmt.Fprintf(&b, "dump %s%02d; ", prefix, i)
			}
		}
	}
	b.WriteString("wait world; wait 1s; ui look to 93 0; wait 210ms; ui look to 93 0; wait 180ms; dump start; screenshot start; ")
	b.WriteString("ui keys tap KeyE; wait 2240ms; dump open; screenshot open; ui look to 90 0; wait 190ms; ")
	b.WriteString("ui mouse hold left; ui keys hold KeyW; wait 2380ms; ui keys up all; ")
	capture("fight", 12, 116)
	b.WriteString("ui mouse up left; ")
	b.WriteString(camera)
	capture(scene, 36, 160)
	b.WriteString("quit")
	return b.String(), nil
}
