package main

import (
	"fmt"
	"io"

	"spirelight/internal/green"
)

const smokeFrames = green.Frames
const smokeFirst = green.FirstTick

func smokeScript() string { return green.Script() }

func smokeReport(out io.Writer, dir string, threshold, cluster int) (bool, error) {
	return particleReport(out, dir, smokeScript(), threshold, cluster, smokeFrames, 1920, 1080, func(i, prev int) (string, timingDump, error) {
		name := fmt.Sprintf("p%d", i)
		d, err := particleState(dir, name, smokeFirst+i*8, prev, "live", true)
		return name, d, err
	})
}
