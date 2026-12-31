"""Compare medpac requests and K1 outcomes in two local hybrid QA replays."""
import argparse
import hashlib
import json
from pathlib import Path
import re

import compare_routes
from round_check import EVENTS, FINISH, summarize
from run_chain import counts, require


EDGE = re.compile(r"spire-medpac ms=(\d+) policy=(original|3000|6000|skip) from=(\d+) sent=(true|false)")


def requests(lines, policy, start):
    """Check all attempts including the carried cooldown before the change."""
    require(start >= 0 and policy in ("original", "3000", "6000", "skip")
            and (policy != "original" or start == 0), "Invalid medpac policy.")
    previous = last_sent = None
    finished = False
    events = []
    for line in lines:
        if FINISH.fullmatch(line):
            require(not finished, "Joined traces.")
            finished = True
        if not line.startswith("spire-medpac"):
            continue
        row = EDGE.fullmatch(line)
        require(not finished and row and row[2] == policy and int(row[3]) == start,
                "Unexpected medpac trace or policy.")
        now, sent = int(row[1]), row[4] == "true"
        require(now % 8 == 0 and (previous is None or now > previous), "Invalid attempt clock.")
        expected = True
        if now >= start and policy != "original":
            expected = policy != "skip" and (last_sent is None or now - last_sent >= int(policy))
        require(sent == expected, "Attempt disagrees with last sent request.")
        if sent:
            last_sent = now
        previous = now
        events.append((now, sent))
    require(finished and events and events[-1][0] >= start, "No complete interval with attempts.")
    return events


def interval(events, start, end):
    selected = [sent for ms, sent in events if start <= ms < end]
    return dict(attempts=len(selected), sent=sum(selected))


def replay(root, policy, start):
    root = root.resolve(strict=True)
    log = root / "check.log"
    runs = (root / "kjk-artifacts/runs").resolve(strict=True)
    require(runs.is_relative_to(root) and log.resolve(strict=True) == log, "Unexpected replay layout.")
    path = compare_routes.locate(log, runs, log_root=root)
    facts = json.loads(path.read_bytes())
    lines = log.read_text(encoding="utf-8-sig").splitlines()
    result = summarize(lines)
    totals = counts(facts)
    require(all(totals[k] == result[k] for k in ("goals", "missing"))
            and not any(totals[k] for k in ("runaways", "faults", "aborted", "gaps"))
            and len(result["timeouts"]) == facts["hybrid"]["classic_clicks_given_up"],
            "Trace disagrees with replay report.")
    events = requests(lines, policy, start)
    require(facts["goals"][0]["started_ms"] <= events[0][0] <= events[-1][0] <= facts["ms"]
            and facts["goals"][-1]["ended_ms"] <= facts["ms"],
            "Attempt outside the replay clock.")
    windows = []
    for line in lines:
        if line.startswith("spire-qa stuck "):
            stop = EVENTS["stuck"].fullmatch(line.split(" ", 2)[2])
            end = int(stop["ms"])
            elapsed = int(stop["elapsed"])
            require(facts["goals"][0]["started_ms"] <= end - elapsed < end <= facts["ms"],
                    "Timeout outside the replay clock.")
            windows.append(dict(interval(events, end - elapsed, end), elapsed_ms=elapsed))
    return facts, events, windows


def simulation(facts):
    """Drop only the two kinds of host timing, keeping simulation times."""
    data = dict(facts)
    data.pop("wall_ms", None)
    data["goals"] = [{k: v for k, v in g.items() if k != "wall_ms"} for g in facts["goals"]]
    return data


def comparison(control, variant, policy, start):
    def save(root):
        path = root / "start.kjkv"
        require(path.is_file() and not path.is_symlink() and path.stat().st_size > 0, "Missing QA save.")
        with path.open("rb") as src:
            return hashlib.file_digest(src, "sha256").digest()

    require(control.resolve() != variant.resolve() and save(control) == save(variant),
            "Use independent runs from the same checkpoint.")
    a, left, before = replay(control, "original", 0)
    b, right, after = replay(variant, policy, start)
    delta = compare_routes.compare(a, b)
    x, y = simulation(a), simulation(b)

    def prefix(row):
        return [goal for goal in row["goals"] if goal["ended_ms"] <= start]

    require(prefix(x) == prefix(y) and [e for e in left if e[0] < start] == [e for e in right if e[0] < start],
            "Replays already differ before the intervention.")
    require(policy == "original" or any(not sent for _, sent in right), "No requests suppressed.")
    # A shorter chain can still spend longer on the goal being tested.
    # Select the active goal, skipping any zero-duration goals at the boundary.
    def focus(row):
        at = max(start, row["goals"][0]["started_ms"])
        for index, goal in enumerate(row["goals"], 1):
            if goal["started_ms"] <= at < goal["ended_ms"]:
                return index, goal
        raise ValueError("No active goal at the intervention.")

    i, ga = focus(x)
    j, gb = focus(y)
    require(i == j and all(ga.get(key) == gb.get(key) for key in ("goal", "module", "started_ms")),
            "Different active goals at the intervention.")
    durations = [g["ended_ms"] - g["started_ms"] for g in (ga, gb)]
    changes = [interval(events, start, row["ms"] + 1) for row, events in ((a, left), (b, right))]
    return dict(policy=policy, start_ms=start, requests=changes, timeout_requests=[before, after],
                goal_number=i, goal_ms=durations, same_simulation=x == y, same_requests=left == right,
                fights=[len(row["fights"]) for row in (a, b)], delta=delta)


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    cli.add_argument("control", type=Path)
    cli.add_argument("variant", type=Path)
    cli.add_argument("--policy", choices=("original", "3000", "6000", "skip"), required=True)
    cli.add_argument("--start", type=int, required=True)
    args = cli.parse_args()
    print(json.dumps(comparison(args.control, args.variant, args.policy, args.start), indent=2))
