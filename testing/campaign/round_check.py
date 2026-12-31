"""Summarize Classic target timeouts in one local K1 .round. playthrough log."""
import argparse
from collections import deque
import json
from pathlib import Path
import re
import sys

# These fields are emitted by Spire-Light-Round-K1.patch on an 8 ms step.
EVENTS = {
    "step": re.compile(
        r"ms=(?P<ms>\d+) actor=(?P<actor>\d+) target=(?P<foe>\d+) next=\d+ "
        r"cc=(?P<cc>\d+) nav=(?P<nav>true|false) moving=(?P<moving>true|false) "
        r"active=(?P<active>true|false) round=\d+ queued=(?P<count>\d+) "
        r"front=(?:None|Some\(\((?P<kind>\d+), (?P<dest>\d+)\)\))"),
    "reach": re.compile(
        r"ms=(?P<ms>\d+) actor=(?P<actor>\d+) foe=(?P<foe>\d+) "
        r"dist_cm=(?P<dist>\d+) reach_cm=(?P<reach>\d+) los=(?P<los>true|false) nav=(?P<nav>true|false)"),
    "stagger": re.compile(r"ms=(?P<ms>\d+) actor=(?P<actor>\d+) foe=(?P<foe>\d+) until=(?P<until>\d+)"),
    "stuck": re.compile(
        r"ms=(?P<ms>\d+) foe=SimId\((?P<foe>\d+)\) distance=(?P<distance>\d+\.\d\d) hp=-?\d+ elapsed=(?P<elapsed>\d+)"),
}
FINISH = re.compile(
    r"playthrough: (\d+) goals, (\d+) met, 0 blocked; [\d.]+ s of play; faults 0, "
    r"runaways 0, aborted 0, gaps 0, missing scripts (\d+)")
STUNNED, ATTACK, ITEM = 1, 1, 4
SAMPLE_MS = 512


def window(events, stop):
    end, elapsed = int(stop["ms"]), int(stop["elapsed"])
    start = end - elapsed
    if start < 0 or not 6000 <= elapsed <= 12000:
        raise ValueError("Invalid timeout length.")
    records = [(event, row) for ms, event, row in events if start <= ms < end]
    steps = [row for event, row in records if event == "step"]
    expected = list(range(start + (-start % SAMPLE_MS), end, SAMPLE_MS))
    if [int(s["ms"]) for s in steps] != expected:
        raise ValueError("Missing or repeated samples in timeout.")
    if any(s["actor"] != "0" or s["foe"] != stop["foe"] for _, s in records):
        raise ValueError("Mixed actors or targets. Inspect the interval locally.")
    hits = [s for event, s in records if event == "reach"]
    clear = [int(s["dist"]) - int(s["reach"]) for s in hits if s["los"] == "true"]
    return dict(
        elapsed_ms=elapsed, distance_m=float(stop["distance"]), samples=len(steps),
        stunned=sum(bool(int(s["cc"]) & STUNNED) for s in steps),
        active=sum(s["active"] == "true" for s in steps),
        item_front=sum(s["kind"] == str(ITEM) for s in steps),
        attack_front=sum(s["kind"] == str(ATTACK) and s["dest"] == s["foe"] for s in steps),
        pursuing=sum(s["nav"] == s["moving"] == "true" for s in steps),
        checks=len(hits), visible=len(clear), in_reach=sum(gap <= 0 for gap in clear),
        clear_gap_cm=[min(clear), max(clear)] if clear else None,
        stagger=sum(event == "stagger" for event, _ in records),
    )


def pursuit_sample(step, reach):
    """Match only the same tick, controlled character and queued target."""
    if step is None or step["ms"] != reach["ms"] or step["actor"] != "0" or reach["actor"] != "0":
        return None
    if (step["foe"] != reach["foe"] or step["dest"] != reach["foe"] or step["kind"] != str(ATTACK)
            or step["cc"] != "0" or step["active"] != "false"
            or not all(v == "true" for v in (step["nav"], step["moving"], reach["nav"], reach["los"]))
            or int(reach["dist"]) <= int(reach["reach"])):
        return None
    return reach["foe"], int(reach["dist"]), int(reach["reach"])


def longest_pursuit(events):
    # A sampled plateau can also occur without a QA timeout. Damage to the
    # target between samples can reset the QA player's progress timer.
    step = previous = best = None
    count = 0
    for now, event, row in events:
        if event == "step":
            step = row
        elif event == "reach":
            sample = pursuit_sample(step, row)
            if sample is None:
                previous = None
                continue
            count = count + 1 if previous == (now - SAMPLE_MS, sample) else 1
            previous = (now, sample)
            if count > 1 and (best is None or count > best["samples"]):
                best = dict(samples=count, span_ms=(count - 1) * SAMPLE_MS,
                            distance_cm=sample[1], reach_cm=sample[2])
        else:
            previous = None
    return best


def summarize(lines, *, next_candidate=False):
    loads = samples = 0
    history, results, finish = deque(), [], None
    events = []
    last = -1
    for line in lines:
        line = line.rstrip("\r\n")
        if line.endswith("spire-qa k1-next applied"):
            loads += 1
            continue
        if line.startswith("playthrough: ") and " goals," in line:
            if finish or not (finish := FINISH.fullmatch(line)) or finish[1] != finish[2] or int(finish[1]) < 1:
                raise ValueError("Expected one completed route.")
        if not line.startswith("spire-qa "):
            continue
        _, event, data = line.split(" ", 2)
        if event not in EVENTS:
            continue
        match = EVENTS[event].fullmatch(data)
        if not match or finish:
            raise ValueError("Malformed event or concatenated routes.")
        now = int(match["ms"])
        if now < last or now % 8:
            raise ValueError("Inconsistent simulation clock.")
        last = now
        events.append((now, event, match))
        while history and history[0][0] < now - 12000:
            history.popleft()
        if event == "stuck":
            results.append(window(history, match))
        else:
            if event == "step" and (now % SAMPLE_MS or (match["kind"] is None) != (match["count"] == "0")):
                raise ValueError("Inconsistent round sample.")
            samples += event == "step"
            history.append((now, event, match))
    if not samples or not finish:
        raise ValueError("Need a completed .round. trace with combat samples.")
    if bool(loads) != next_candidate:
        raise ValueError("Check --next-candidate against the observed AI library loads.")
    return dict(goals=int(finish[1]), missing=int(finish[3]), next_loads=loads,
                timeouts=results, longest_pursuit=longest_pursuit(events))


def main():
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    parser.add_argument("log", type=Path)
    parser.add_argument("--next-candidate", action="store_true", help="require experimental AI loads")
    args = parser.parse_args()
    with args.log.open(encoding="utf-8-sig", errors="replace") as log:
        print(json.dumps(summarize(log, next_candidate=args.next_candidate), indent=2))


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError) as exc:
        sys.exit(f"Round check stopped. {exc}")
