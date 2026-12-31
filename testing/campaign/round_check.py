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


# Additional observations are deliberately outside EVENTS. They describe
# the movement command on the same tick, not another step of the round.
MOTION = {
    "steer": re.compile(
        r"ms=(\d+) actor=(\d+) foe=(\d+) ground=(true|false) held=(true|false) "
        r"forward=(-?\d+) right=(-?\d+) range=(\d+) x=(-?\d+) y=(-?\d+) z=(-?\d+) "
        r"dx=(-?\d+) dy=(-?\d+) dz=(-?\d+)"),
    "body": re.compile(
        r"ms=(\d+) actor=(\d+) who=(\d+) space=(\d+) still=(true|false) "
        r"dx=(-?\d+) dy=(-?\d+) dz=(-?\d+)"),
    "walker": re.compile(
        r"ms=(\d+) actor=(\d+) foe=(\d+) ground_goal=(-?\d+,-?\d+,-?\d+) goal=(-?\d+,-?\d+,-?\d+) "
        r"has_waypoint=(true|false) waypoint=(-?\d+,-?\d+,-?\d+) next=(true|false) link=(true|false) "
        r"beside=(true|false) stuck=(true|false) stage=(\d+) stalls=(\d+) bumps=(\d+) since=(\d+) direct=(-1|0|1)"),
}


def motion_summary(observed, end, foe, length):
    """Match only the stationary-distance interval, even on a long route."""
    samples, walkers = [], []
    ticks = range(end - (length-1)*SAMPLE_MS, end+1, SAMPLE_MS)
    for t in ticks:
        fields = observed.get(t, {})
        steer = fields.get(("steer", foe))
        target = fields.get(("body", foe))
        actor = fields.get(("body", "0"))
        if not (steer and target and actor) or any(k != "body" and v != foe for k, v in fields):
            raise ValueError("Missing or mixed movement samples during pursuit.")
        if actor[5:] != ("0", "0", "0") or target[5:] != steer[11:]:
            raise ValueError("Body and navigation goal do not match.")
        samples.append((steer, target, sum(k == "body" for k, _ in fields)))
        if ("walker", foe) in fields:
            walkers.append(fields["walker", foe])
    data = dict(
        samples=length, zero_input=sum(s[5:7] == ("0", "0") for s, _, _ in samples),
        held=sum(s[4] == "true" for s, _, _ in samples),
        ground=sum(s[3] == "true" for s, _, _ in samples),
        distinct_positions_mm=len({s[8:11] for s, _, _ in samples}),
        distinct_goal_offsets_mm=len({s[11:] for s, _, _ in samples}),
        ranges_mm=sorted({int(s[7]) for s, _, _ in samples}),
        nearby_others_max=max(n-2 for _, _, n in samples),
        actor_spaces_mm=sorted({int(observed[t]["body", "0"][3]) for t in ticks}),
        target_spaces_mm=sorted({int(b[3]) for _, b, _ in samples}),
    )
    if walkers:
        if len(walkers) != length:
            raise ValueError("Incomplete walker samples.")
        # A future since_ms with no waypoint is KOTOR's pathfinding wait.
        waits = [(int(w[14]), int(w[14]) - int(w[0])) for w in walkers
                 if w[5] == "false" and int(w[14]) > int(w[0])]
        data["walker"] = dict(
            waiting=len(waits), deadlines=len({deadline for deadline, _ in waits}),
            max_remaining_ms=max((ms for _, ms in waits), default=0),
            with_waypoint=sum(w[5] == "true" for w in walkers),
            beside=sum(w[9] == "true" for w in walkers), stuck=sum(w[10] == "true" for w in walkers),
            direct=sum(w[15] == "1" for w in walkers), unchecked=sum(w[15] == "-1" for w in walkers),
            goal_differs=sum(w[3] != w[4] for w in walkers),
            stages=sorted({int(w[11]) for w in walkers}))
    return data


def longest_pursuit(events, observed=None):
    # A sampled plateau can also occur without a QA timeout. Damage to the
    # target between samples can reset the QA player's progress timer.
    step = previous = best = None
    end = foe = None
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
                end, foe = now, sample[0]
                best = dict(samples=count, span_ms=(count - 1) * SAMPLE_MS,
                            distance_cm=sample[1], reach_cm=sample[2])
        else:
            previous = None
    if observed is not None and best is not None:
        best["steering"] = motion_summary(observed, end, foe, best["samples"])
    return best


def summarize(lines, *, next_candidate=False, steering=False):
    loads = samples = 0
    history, results, finish = deque(), [], None
    events = []
    observed = {} if steering else None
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
        if steering and event in MOTION:
            match = MOTION[event].fullmatch(data)
            if not match or finish or int(match[1]) % SAMPLE_MS:
                raise ValueError("Invalid movement observation.")
            if match[2] == "0":
                sample = observed.setdefault(int(match[1]), {})
                key = event, match[3]
                if key in sample:
                    raise ValueError("Duplicate movement observation.")
                sample[key] = match.groups()
            continue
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
                timeouts=results, longest_pursuit=longest_pursuit(events, observed))


def main():
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    parser.add_argument("log", type=Path)
    parser.add_argument("--next-candidate", action="store_true", help="require experimental AI loads")
    parser.add_argument("--steering", action="store_true", help="check input and body positions during the longest pursuit")
    args = parser.parse_args()
    with args.log.open(encoding="utf-8-sig", errors="replace") as log:
        print(json.dumps(summarize(log, next_candidate=args.next_candidate, steering=args.steering), indent=2))


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError) as exc:
        sys.exit(f"Round check stopped. {exc}")
