"""Verify zero-time K1 dark finale reloads from a single medpac replay."""
import argparse
import hashlib
import json
from pathlib import Path

from check_pace import interval, replay, simulation
from compare_routes import locate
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
                              medpac=interval(events, first, goal["ended_ms"]))
    return result


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    cli.add_argument("origin", type=Path)
    cli.add_argument("reloads", type=Path, nargs=len(POINTS), metavar="PROBE")
    cli.add_argument("--policy", choices=("original", "3000", "6000", "skip"), required=True)
    cli.add_argument("--start", type=int, required=True)
    cli.add_argument("--prefix", type=Path, help="Optional replay ending after goal 11.")
    cli.add_argument("--entry", type=Path, help="Matching prefix ending on the save at goal 10.")
    args = cli.parse_args()
    if args.entry and not args.prefix:
        cli.error("--entry requires --prefix")
    facts, events, _ = replay(args.origin, args.policy, args.start)
    report = inspect(args.origin, facts, args.reloads)
    if args.prefix:
        report["prefix"] = prefix_check(args.origin, facts, events, args.prefix, args.policy, args.start, args.entry)
        if args.entry:
            require(report["prefix"]["interval"]["horde_at_entry"] == report["checkpoints"][1]["horde"],
                    "Save reload and command-deck entry disagree.")
    print(json.dumps(report, indent=2))
