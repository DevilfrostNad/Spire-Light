"""Verify zero-time K1 dark finale reloads from a single medpac replay."""
import argparse
import hashlib
import json
import math
from pathlib import Path
import re

from check_pace import interval, replay, simulation
from compare_routes import locate
from round_check import FINISH
from run_chain import require


POINTS = ((7, "deck2", "sta_m45ab"), (10, "command", "sta_m45ac"),
          (17, "bastila", "sta_m45ac"), (22, "generators", "sta_m45ac"),
          (38, "malak", "sta_m45ad"))


def digest(root, rel):
    path = root / rel
    require(path.resolve(strict=True) == path and path.is_file() and path.stat().st_size > 0,
            "Expected an ordinary local checkpoint.")
    with path.open("rb") as src:
        return hashlib.file_digest(src, "sha256").digest()


def value(data):
    numbers = data["globals"]
    require(isinstance(numbers, dict), "Missing global numbers.")
    if "K_STA_HORDE" not in numbers:
        return None
    n = numbers["K_STA_HORDE"]
    require(type(n) is int and -128 <= n <= 127, "Invalid K1 number.")
    return n


def inspect(root, data, folders):
    root = root.resolve(strict=True)
    require(len(folders) == len(POINTS) and data["game"] == "k1" and data["verb"] == "playthrough"
            and len(data["goals"]) >= POINTS[-1][0], "Expected the dark K1 replay and five probes.")
    result = []
    for (number, name, module), folder in zip(POINTS, folders):
        marker = data["goals"][number - 1]
        tick = marker["ended_ms"]
        require(marker["goal"] == f"save dk_sf_{name}" and marker["module"] == module
                and marker["met"] is True and type(tick) is int and tick >= 0 and tick % 8 == 0,
                "Unexpected save goal or simulation clock.")
        folder = folder.resolve(strict=True)
        source = f"kjk-artifacts/checkpoints/k1-hybrid/dk_sf_{name}.kjkv"
        require(digest(root, source) == digest(folder, "start.kjkv"), "Wrong checkpoint.")
        runs = folder / "kjk-artifacts/runs"
        require(runs.resolve(strict=True) == runs, "Unexpected report directory.")
        path = locate(folder / "check.log", runs, log_root=folder)
        report = json.loads(path.read_bytes())
        require(report["game"] == "k1" and report["verb"] == "playthrough"
                and report["module"] == "@start.kjkv" and report["git"] == data["git"]
                and len(report["goals"]) == 1, "Wrong reload report.")
        goal = report["goals"][0]
        require(goal["goal"] == "wait 0s" and goal["met"] is True and goal["module"] == module
                and goal["started_ms"] == goal["ended_ms"] == report["ms"] == tick,
                "Probe moved or advanced time.")
        require(not any(report[k] for k in ("runs", "missing", "faults", "gaps", "aborted",
                                            "runaways", "blocked", "fights"))
                and not report.get("strayed") and not report["hybrid"]["classic_steps"]
                and not report["hybrid"]["action_steps"], "Unexpected activity during reload.")
        result.append(dict(goal=number, ms=tick, horde=value(report)))
    return dict(checkpoints=result, final=value(data))


def checked_cut(origin, full, events, prefix, policy, start, count):
    """Match the original replay up to one of the two command-deck boundaries."""
    base, cut = origin.resolve(strict=True), prefix.resolve(strict=True)
    require(base != cut and digest(base, "start.kjkv") == digest(cut, "start.kjkv"),
            "Prefix did not use the original save.")
    short, attempts, _ = replay(cut, policy, start)
    require(short["git"] == full["git"] and short["game"] == full["game"] == "k1"
            and short["verb"] == full["verb"] == "playthrough" and short.get("module") == full.get("module")
            and not short.get("blocked") and len(short["goals"]) == count
            and simulation(short)["goals"] == simulation(full)["goals"][:count],
            "Unmatched command-deck prefix.")
    for slot in ("landed", "deck2", "command"):
        ref = f"kjk-artifacts/checkpoints/k1-hybrid/dk_sf_{slot}.kjkv"
        require(digest(base, ref) == digest(cut, ref), "Prefix checkpoint differs.")
    last = short["goals"][-1]
    end = last["ended_ms"]
    at_save = count == 10
    matched = last["goal"] == "save dk_sf_command" if at_save else last["goal"].startswith("use ")
    require(last["met"] is True and last["module"] == "sta_m45ac" and matched
            and type(end) is int and end >= 0 and end % 8 == 0
            and short["ms"] == end + (0 if at_save else 8)
            and attempts == [e for e in events if e[0] < end],
            "Unexpected stop time or request history.")
    # A fight still in progress at the stop may have fewer recorded hits.
    fights = short["fights"]
    reference = [fight for fight in full["fights"] if round(fight["at_s"] * 1000) <= end]
    require(len(fights) == len(reference) and fights[:-1] == reference[:-1]
            and (not fights or fights[-1]["at_s"] == reference[-1]["at_s"]),
            "Earlier fights differ.")
    return short, fights != reference, len(attempts)


SPAWN_SCRIPTS = ("k_psta_spawnhb2", "k_sta_spawnstart", "k_sta_spawnreset", "k_sta_spawnstop")


def script_delta(entry, stop, full):
    """Bound all cumulative counters, but only report command-deck spawn events."""
    totals = [data["runs"] for data in (entry, stop, full)]
    for runs in totals:
        require(isinstance(runs, dict) and all(isinstance(k, str) and k and type(v) is int and v >= 0
                                               for k, v in runs.items()), "Invalid script counters.")
    before, after, final = totals
    require(all(v <= after.get(k, 0) for k, v in before.items())
            and all(v <= final.get(k, 0) for k, v in after.items()), "Script totals decreased.")
    require(before.get(SPAWN_SCRIPTS[0], 0) == 0 and after.get(SPAWN_SCRIPTS[0], 0) > 0,
            "Expected the first command-deck heartbeat inside the interval.")
    return {k: after.get(k, 0) - before.get(k, 0) for k in SPAWN_SCRIPTS}


def hit_spans(full, short, start, end):
    """Report KJK hit groups that started during the goal, including their later extent."""
    def stamp(seconds):
        require(type(seconds) in (float, int) and 0 <= seconds < 2**64 / 1000 and math.isfinite(seconds),
                "Invalid dark finale time.")
        # KJK stores f32 seconds. Allow for rounding at both conversions
        # (absolute milliseconds to float, then division by 1000).
        ms = round(seconds * 125) * 8
        tolerance = max(0.001, ms * 2**-23)
        require(tolerance < 4 and abs(ms - seconds * 1000) <= tolerance,
                "Hit time is ambiguous or off the simulation clock.")
        return ms

    require(len(short["fights"]) <= len(full["fights"]), "Unmatched hit groups.")
    out = []
    previous = None
    for ref, cut in zip(full["fights"], short["fights"]):
        first = stamp(cut["at_s"])
        if first < start:
            continue
        last = first + stamp(cut["kjk"]["seconds"])
        full_last = first + stamp(ref["kjk"]["seconds"])
        require(first == stamp(ref["at_s"]) and first <= end and last <= end + 8
                and (previous is None or first > previous + 10_000),
                "Inconsistent KJK hit group.")
        require(ref == cut or full_last > end and last < full_last,
                "A completed hit group changed.")
        out.append(dict(first_ms=first - start, last_ms=last - start, full_last_ms=full_last - start))
        previous = full_last
    return out


def prefix_check(origin, full, events, prefix, policy, start, entry=None):
    """Optionally isolate activity between the command-deck save and first interaction."""
    short, partial, attempts = checked_cut(origin, full, events, prefix, policy, start, 11)
    result = dict(stop_ms=short["ms"], requests=attempts,
                  horde=value(short), different_last_fight=partial)
    if entry is None:
        return result
    begin, changed, _ = checked_cut(origin, full, events, entry, policy, start, 10)
    first = begin["ms"]
    goal = short["goals"][-1]
    require(not changed and goal["goal"] == "use sta45c_medium1" and goal["started_ms"] == first
            and first < goal["ended_ms"] and value(begin) is not None and value(short) is not None,
            "Expected the first command-deck interaction immediately after the save.")
    result["interval"] = dict(start_ms=first, duration_ms=goal["ended_ms"] - first,
                              horde_at_entry=value(begin), calls=script_delta(begin, short, full),
                              hits=hit_spans(full, short, first, goal["ended_ms"]),
                              medpac=interval(events, first, goal["ended_ms"]))
    return result


WRITE = re.compile(
    r"spire-horde ms=([0-9]+) script=(heartbeat|start|reset|other) "
    r"actor=(none|seat|party|outside) old=(unset|-?[0-9]+) new=(-?[0-9]+)")


def write_summary(lines, prefix):
    """Count assignments separately from changes. Never reproduce log lines."""
    segment = prefix["interval"]
    begin, stop = segment["start_ms"], prefix["stop_ms"]
    current = segment["horde_at_entry"]
    calls = segment["calls"]
    bound = dict(zip(("heartbeat", "start", "reset"), SPAWN_SCRIPTS[:3]))
    require(stop == begin + segment["duration_ms"] + 8, "Unexpected reporting boundary.")
    previous = begin
    finished = False
    events = []
    counts = {}
    for line in lines:
        if end := FINISH.fullmatch(line):
            require(not finished and end.groups()[:2] == ("11", "11"),
                    "Joined traces or wrong goal count.")
            finished = True
        if not line.startswith("spire-horde"):
            continue
        row = WRITE.fullmatch(line)
        require(not finished and row, "Unexpected counter trace.")
        clock, script, actor, old, new = row.groups()
        clock, new = int(clock), int(new)
        require(previous <= clock <= stop and clock % 8 == 0, "Invalid counter clock.")
        require(old != "unset" and int(old) == current and -128 <= new <= 127,
                "Incomplete or inconsistent counter history.")
        counts[script] = counts.get(script, 0) + 1
        if script in bound:
            require(counts[script] <= calls[bound[script]], "More writes than script calls.")
        events.append(dict(elapsed_ms=clock - begin, script=script, actor=actor, old=current, new=new))
        current, previous = new, clock
    require(finished and events and current == prefix["horde"], "Missing trace or unmatched final value.")
    return dict(assignments=len(events), changes=sum(e["old"] != e["new"] for e in events),
                writes_by_script=counts, events=events)


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    cli.add_argument("origin", type=Path)
    cli.add_argument("reloads", type=Path, nargs=len(POINTS), metavar="PROBE")
    cli.add_argument("--policy", choices=("original", "3000", "6000", "skip"), required=True)
    cli.add_argument("--start", type=int, required=True)
    cli.add_argument("--prefix", type=Path, help="Optional replay ending after goal 11.")
    cli.add_argument("--entry", type=Path, help="Matching prefix ending on the save at goal 10.")
    cli.add_argument("--writes", action="store_true", help="Verify command-deck writes in the goal 11 log.")
    args = cli.parse_args()
    if args.writes and not args.entry:
        cli.error("--writes requires --entry and --prefix")
    if args.entry and not args.prefix:
        cli.error("--entry requires --prefix")
    facts, events, _ = replay(args.origin, args.policy, args.start)
    report = inspect(args.origin, facts, args.reloads)
    if args.prefix:
        report["prefix"] = prefix_check(args.origin, facts, events, args.prefix, args.policy, args.start, args.entry)
        if args.entry:
            require(report["prefix"]["interval"]["horde_at_entry"] == report["checkpoints"][1]["horde"],
                    "Save reload and command-deck entry disagree.")
            if args.writes:
                with (args.prefix / "check.log").open(encoding="utf-8-sig") as file:
                    lines = (line.rstrip("\r\n") for line in file)
                    report["writes"] = write_summary(lines, report["prefix"])
    print(json.dumps(report, indent=2))
