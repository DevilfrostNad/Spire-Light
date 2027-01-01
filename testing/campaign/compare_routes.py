"""Compare two local K1 hybrid chains, reporting aggregate changes only."""
import argparse
from collections import Counter
import json
from pathlib import Path
import re

from run_chain import combat_counts, counts, require, validate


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


def route_counts(row):
    """Keep absent legacy events unknown without relaxing new-run validation."""
    if isinstance(row, dict) and "runaways" not in row:
        totals = counts(dict(row, runaways=[]))
        del totals["runaways"]
        return totals
    totals = counts(row)
    require(all(isinstance(event, str) and event.strip() for event in row["runaways"]),
            "Invalid runaway event.")
    return totals


def records(root):
    runs = (root / "kjk-artifacts/runs").resolve(strict=True)
    logs = list(runs.glob("*/*.log"))
    names = {path.stem for path in logs}
    require(len(logs) == 29 and all(re.fullmatch(r"[a-z0-9_]+", n) for n in names),
            "Expected one local log for each of the 29 routes.")
    paths = {f.stem: locate(f, runs) for f in logs}
    require(len({p.resolve() for p in paths.values()}) == 29, "A route report was reused.")
    # The only report outside the 29 logged routes must be their chain.
    # Older captures can omit runaways; retain all other chain checks.
    remaining = set(runs.glob("*/facts.json")) - set(paths.values())
    require(len(remaining) == 1, "Expected one chain report.")
    chain_path = remaining.pop()
    require(chain_path.resolve(strict=True).is_relative_to(runs) and chain_path.is_file()
            and chain_path.stat().st_size <= 64 << 20, "Unsafe chain report.")
    chain = json.loads(chain_path.read_bytes())
    require(isinstance(chain, dict), "Invalid chain report.")
    validate(chain, names, root / "saves", True)
    rows = {name: json.loads(paths[name].read_bytes()) for name in sorted(paths)}
    totals = Counter()
    for row in rows.values():
        route_counts(row)
        totals.update(combat_counts(row.get("hybrid")))
    require(combat_counts(chain["hybrid"]) == dict(totals),
            "Hybrid totals differ from the per-route reports.")
    return rows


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
    left, right = route_counts(a), route_counts(b)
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
    # Compare exact event multiplicities locally. Do not expose messages,
    # script names, offsets or any identifiers derived from the messages.
    added = removed = None
    if "runaways" in left and "runaways" in right:
        old, new = Counter(a["runaways"]), Counter(b["runaways"])
        added, removed = (new - old).total(), (old - new).total()
    absent = object()
    fields = {key: a["party"].get(key, absent) != b["party"].get(key, absent) for key in PARTY_FIELDS}
    return dict(same_goals=x == y, same_party=a["party"] == b["party"],
                timing=timing(a["goals"], b["goals"]),
                goals_added=(after - before).total(), goals_removed=(before - after).total(),
                runaways_added=added, runaways_removed=removed,
                goals_reordered=before == after and x != y, party_changes=fields,
                same_fights=a["fights"] == b["fights"], simulation_delta_ms=b["ms"] - a["ms"],
                changed={k: changed_keys(a[k], b[k]) for k in ("flags", "globals", "missing", "gaps")},
                diagnostics={k: [left[k], right[k]] for k in left if k in right and left[k] != right[k]},
                combat={k: [l_combat[k], r_combat[k]] for k in l_combat if l_combat[k] != r_combat[k]})


def comparison(before, after):
    require(before.keys() == after.keys(), "Different route sets.")
    results = {name: compare(before[name], after[name]) for name in sorted(before)}
    covered = [r for r in results.values() if r["runaways_added"] is not None]
    return {"routes": len(results),
            "different_goals": sum(not r["same_goals"] for r in results.values()),
            "goals_added": sum(r["goals_added"] for r in results.values()),
            "goals_removed": sum(r["goals_removed"] for r in results.values()),
            "runaway_routes_compared": len(covered),
            "runaways_added": sum(r["runaways_added"] for r in covered) if covered else None,
            "runaways_removed": sum(r["runaways_removed"] for r in covered) if covered else None,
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
