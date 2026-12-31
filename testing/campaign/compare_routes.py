"""Compare two local K1 hybrid chains, reporting aggregate changes only."""
import argparse
from collections import Counter
import json
from pathlib import Path
import re

from run_chain import combat_counts, counts, read_reports, require, validate


REPORT = re.compile(rb"(?m)^facts: kjk-artifacts[\\/]runs[\\/](\d{8}-\d{6}-\d+)[\\/]facts\.json\r?$")


def locate(log, runs, *, log_root=None):
    """Match only a KJK run ID, never a path supplied by a log."""
    require(log.resolve(strict=True).is_relative_to(runs if log_root is None else log_root)
            and log.is_file() and log.stat().st_size <= 64 << 20, "Unsafe run log.")
    matches = REPORT.findall(log.read_bytes())
    require(len(matches) == 1, "Missing or ambiguous route report.")
    report = runs / matches[0].decode("ascii") / "facts.json"
    require(report.resolve(strict=True).is_relative_to(runs) and report.is_file()
            and report.stat().st_size <= 64 << 20, "Unsafe route report.")
    return report


def records(root):
    runs = (root / "kjk-artifacts/runs").resolve(strict=True)
    chain, _ = read_reports(runs)
    logs = list(runs.glob("*/*.log"))
    names = {path.stem for path in logs}
    require(len(logs) == 29 and all(re.fullmatch(r"[a-z0-9_]+", n) for n in names),
            "Expected one local log for each of the 29 routes.")
    validate(chain, names, root / "saves", True)
    paths = {f.stem: locate(f, runs) for f in logs}
    require(len({p.resolve() for p in paths.values()}) == 29, "A route report was reused.")
    return {name: json.loads(paths[name].read_bytes()) for name in sorted(paths)}


def changed_keys(a, b):
    require(isinstance(a, dict) and isinstance(b, dict), "Expected a state map.")
    return sum(k not in a or k not in b or a[k] != b[k] for k in a.keys() | b.keys())


PARTY_FIELDS = ("carried", "gold", "health", "player", "worn")


def timing(left, right):
    """Compare only consecutive matching goals, keeping inherited time separate."""
    for goals in (left, right):
        prior = 0
        for goal in goals:
            start, end = goal.get("started_ms"), goal.get("ended_ms")
            require(type(start) is int and type(end) is int and prior <= start <= end,
                    "Invalid simulation clock in goal sequence.")
            prior = end
    shared = changed = 0
    first = None
    for a, b in zip(left, right):
        if a["goal"] != b["goal"] or a.get("module") != b.get("module"):
            break
        shared += 1
        before = a["ended_ms"] - a["started_ms"]
        after = b["ended_ms"] - b["started_ms"]
        if before != after:
            changed += 1
            if first is None:
                first = dict(number=shared, before_ms=before, after_ms=after)
    return dict(start_delta_ms=right[0]["started_ms"] - left[0]["started_ms"],
                matched_prefix=shared, changed_durations=changed, first_duration_change=first)


def compare(a, b):
    left, right = counts(a), counts(b)
    l_combat, r_combat = combat_counts(a["hybrid"]), combat_counts(b["hybrid"])
    for row in (a, b):
        require(type(row["ms"]) is int and row["ms"] >= 0
                and all(isinstance(g.get("goal"), str) and g["goal"] for g in row["goals"])
                and isinstance(row["party"], dict) and isinstance(row["fights"], list),
                "Incomplete route state.")
    # Repeated fight loops are meaningful. Count each occurrence and
    # distinguish a pure change in order from an added or omitted goal.
    x, y = ([g["goal"] for g in row["goals"]] for row in (a, b))
    before, after = Counter(x), Counter(y)
    absent = object()
    fields = {key: a["party"].get(key, absent) != b["party"].get(key, absent) for key in PARTY_FIELDS}
    return dict(same_goals=x == y, same_party=a["party"] == b["party"],
                timing=timing(a["goals"], b["goals"]),
                goals_added=(after - before).total(), goals_removed=(before - after).total(),
                goals_reordered=before == after and x != y, party_changes=fields,
                same_fights=a["fights"] == b["fights"], simulation_delta_ms=b["ms"] - a["ms"],
                changed={k: changed_keys(a[k], b[k]) for k in ("flags", "globals", "missing", "gaps")},
                diagnostics={k: [left[k], right[k]] for k in left if left[k] != right[k]},
                combat={k: [l_combat[k], r_combat[k]] for k in l_combat if l_combat[k] != r_combat[k]})


def comparison(before, after):
    require(before.keys() == after.keys(), "Different route sets.")
    results = {name: compare(before[name], after[name]) for name in sorted(before)}
    return {"routes": len(results),
            "different_goals": sum(not r["same_goals"] for r in results.values()),
            "goals_added": sum(r["goals_added"] for r in results.values()),
            "goals_removed": sum(r["goals_removed"] for r in results.values()),
            "different_party": sum(not r["same_party"] for r in results.values()),
            "party_changes": {key: sum(r["party_changes"][key] for r in results.values())
                              for key in PARTY_FIELDS},
            "different_fights": sum(not r["same_fights"] for r in results.values()),
            "different_variables": sum(bool(r["changed"]["flags"] or r["changed"]["globals"])
                                       for r in results.values()),
            "details": results}


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    cli.add_argument("control", type=Path)
    cli.add_argument("candidate", type=Path)
    args = cli.parse_args()
    try:
        require(args.control.resolve() != args.candidate.resolve(), "Use two different runs.")
        print(json.dumps(comparison(records(args.control), records(args.candidate)), indent=2))
    except (ValueError, KeyError, TypeError, OSError) as exc:
        cli.error(str(exc))
