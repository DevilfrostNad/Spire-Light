package main

import (
	"fmt"
	"io"
	"slices"
	"strings"
)

// Exercise the live party change and first door, then look down the corridor
// from the doorway. The player supplies a disposable pre-join save copy.
const cabinFrames = 32

func cabinScript() string {
	var b strings.Builder
	b.WriteString("wait world; wait 1s; await /dialogue/answering == true 25s; wait 20f; ui reply 1; wait 1200ms; dump party; " +
		"ui press BTN_DONE; wait 2s; dump joined; await /dialogue/answering == true 28s; wait 10f; dump reply; " +
		"ui reply 1; wait 1800ms; dump scene; ui portrait 2; wait 500ms; ui target end_door01; wait 400ms; dump trask; " +
		"ui act; wait 2s; await /dialogue/answering == true 25s; wait 8f; dump unlocked; " +
		"ui reply 1; wait 1800ms; dump hero; screenshot hero; camera 21.35 20.25 0.08 13 -4 38; wait 32f; ")
	for i := range cabinFrames {
		yaw := 13 + 2*min(i, cabinFrames-1-i)
		fmt.Fprintf(&b, "camera 21.35 20.25 0.08 %d -4 38; wait 8f; dump p%d; screenshot p%d; ", yaw, i, i)
	}
	b.WriteString("dump outside; quit")
	return b.String()
}

type cabinStep struct {
	Facts struct {
		Sim struct {
			Tick           int
			Module, Source string
			Faults         []any `json:"script_faults"`
		}
		Lead struct {
			Leading *int
			Party   []int
		}
		UI       struct{ Screens []string }
		Dialogue *struct {
			Dialog    string
			Entry     int
			Answering bool
		}
		Target struct{ Object struct{ Tag string } }
		Duel   struct{ Rules string }
		RTWP   struct{ Mode string }
	}
}

func cabinRoute(dir string) (string, int, error) {
	var rules string
	var partner, tick int
	for _, name := range []string{"party", "joined", "reply", "scene", "trask", "unlocked", "hero"} {
		var step cabinStep
		if err := readTiming(dir, name, &step); err != nil {
			return "", 0, err
		}
		f := step.Facts
		if rules == "" {
			rules = f.Duel.Rules
		}
		if f.Sim.Module != "end_m01aa" || f.Sim.Source != "live" || f.Sim.Tick <= tick || f.Sim.Faults == nil || len(f.Sim.Faults) > 0 || f.Duel.Rules != rules ||
			!((rules == "advanced" && f.RTWP.Mode == "kjk.kotor.classic_rtwp") || (rules == "ja" && f.RTWP.Mode == "")) {
			return "", 0, fmt.Errorf("%s: check the cabin save, script faults and combat rules", name)
		}
		tick = f.Sim.Tick
		if name == "joined" && len(f.Lead.Party) == 2 {
			partner = f.Lead.Party[1]
		}
		npc := name == "trask" || name == "unlocked"
		party := []int{0, partner}
		if npc {
			party = []int{partner, 0}
		}
		if name == "party" {
			party = []int{0}
		}
		if !slices.Equal(f.Lead.Party, party) || (name != "party" && partner <= 0) || (npc && (f.Lead.Leading == nil || *f.Lead.Leading != partner)) || (!npc && f.Lead.Leading != nil) {
			return "", 0, fmt.Errorf("%s: unexpected party or leader", name)
		}
		ok := true
		switch name {
		case "party":
			ok = slices.Equal(f.UI.Screens, []string{"party"})
		case "joined", "reply", "unlocked":
			entry := 43
			if name == "unlocked" {
				entry = 39
			}
			ok = f.Dialogue != nil && f.Dialogue.Dialog == "end_trask01" && f.Dialogue.Entry == entry && f.Dialogue.Answering == (name != "joined")
		case "trask":
			ok = f.Target.Object.Tag == "end_door01" && f.Dialogue == nil
		default:
			ok = f.Dialogue == nil
		}
		if !ok || (name != "party" && len(f.UI.Screens) != 0) {
			return "", 0, fmt.Errorf("%s: wrong dialogue, menu or door", name)
		}
	}
	return rules, tick, nil
}

func cabinReport(out io.Writer, dir string, threshold, cluster int) (bool, error) {
	rules, tick, err := cabinRoute(dir)
	if err != nil {
		return false, err
	}
	return particleReport(out, dir, cabinScript(), threshold, cluster, cabinFrames, 1280, 720, func(i, prev int) (string, timingDump, error) {
		var d timingDump
		name := fmt.Sprintf("p%d", i)
		if err := readTiming(dir, name, &d); err != nil {
			return name, d, err
		}
		f := d.Facts
		if d.Frame <= prev || f.Sim.Tick <= tick || f.Sim.Source != "live" || f.Sim.Module != "end_m01aa" || !stateHash.MatchString(f.Sim.Hash) || f.Duel.Rules != rules ||
			f.Pipelines.Total < 1 || f.Pipelines.Failed == nil || *f.Pipelines.Failed != 0 || f.Pipelines.Waiting == nil || *f.Pipelines.Waiting != 0 || len(f.Particles) != 1 {
			return name, d, fmt.Errorf("%s: check cabin simulation and pipelines", name)
		}
		p := f.Particles[0]
		if p.Pixels != 1280*720 || p.Half == nil || *p.Half != 0 || p.Effects != "high" || p.Samples != 1 || p.Quads == nil || *p.Quads <= 0 {
			return name, d, fmt.Errorf("%s: expected full resolution particles at 720p", name)
		}
		tick = f.Sim.Tick
		return name, d, nil
	})
}
