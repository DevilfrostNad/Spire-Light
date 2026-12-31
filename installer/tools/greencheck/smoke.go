package main

import (
	"fmt"
	"io"
	"strings"
)

const smokeFrames = 32
const smokeFirst = 375

// Do not freeze animation here. The following tick needs a running clock.
func smokeScript() string {
	var b strings.Builder
	fmt.Fprintf(&b, "wait world; tick %d; wait 30f; camera 21.35 20.25 0.08 13 -4 38; wait 36f; ", smokeFirst)
	for i := range smokeFrames {
		if i > 0 {
			fmt.Fprintf(&b, "tick %d; ", smokeFirst+8*i)
		}
		if i >= 8 {
			yaw := 13 + 2*min(i-8, smokeFrames-1-i)
			fmt.Fprintf(&b, "camera 21.35 20.25 0.08 %d -4 38; ", yaw)
		}
		fmt.Fprintf(&b, "wait 10f; dump p%d; screenshot p%d; ", i, i)
	}
	b.WriteString("quit")
	return b.String()
}

func smokeReport(out io.Writer, dir string, threshold, cluster int) (bool, error) {
	return particleReport(out, dir, smokeScript(), threshold, cluster, smokeFrames, func(i, prev int) (string, timingDump, error) {
		name := fmt.Sprintf("p%d", i)
		d, err := particleState(dir, name, smokeFirst+i*8, prev, "live", true)
		return name, d, err
	})
}
