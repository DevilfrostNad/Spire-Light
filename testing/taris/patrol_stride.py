"""Sample a straight stretch of the Taris patrol on the rendered floor."""
import argparse
from collections import Counter
import json
import math
from pathlib import Path
import re
import sys

import droid_feet as feet
from turn_check import require

TICKS = range(5160, 6001, 6)
CASES = {"base": (0, 1257), "detail": (0, 1354),
         "base12": (12, 1257), "detail12": (12, 1354)}


def commands():
    start = "wait world; camera 93.58 88.15 1.27 90 -7 46; tick 5040; wait 2500ms; wait 4s; dump start; "
    return start + "".join(f"tick {tick}; dump p{tick}; " for tick in TICKS) + "quit"


def measure(facts, tick, lift, vertices):
    sim, shaders = facts["sim"], facts["pipelines"]
    require(sim["tick"] == tick and sim["hz"] == 125 and sim["module"] == "tar_m02ac"
            and not sim["script_faults"] and sim["cap_hits"] == 0
            and re.fullmatch("[a-f0-9]{64}", sim["hash"]), "Wrong scene, tick or script state.")
    require(facts["rtwp"]["mode"] == "kjk.kotor.classic_rtwp" and facts["ui"]["window"] == [640, 360]
            and shaders["waiting"] == shaders["failed"] == 0 and shaders["total"] > 0,
            "Unexpected mode, resolution or shader state.")
    row = feet.sample(facts, surface="drawn", lift_mm=lift)
    require(row["vertices"] == vertices and row["phase"] == "walk", "Wrong mesh or heading.")
    actor = next(r for r in facts["characters"]["roster"] if r["id"] == 9)
    row["root"] = actor["soles_m"]
    row["digest"] = sim["hash"]
    return row


def summarise(rows):
    require(len(rows) == len(TICKS), "Incomplete patrol.")
    roots = [r["root"] for r in rows]
    require(all(feet.number(r["time"]) for r in rows) and
            all(a["time"] < b["time"] for a, b in zip(rows, rows[1:])), "Render clock stalled.")
    require(all(abs(p[2]) < 0.001 for p in roots)
            and all(a[0] < b[0] and math.dist(a, b) < 0.1 for a, b in zip(roots, roots[1:]))
            and 8.3 < roots[-1][0] - roots[0][0] < 8.5, "Expected the straight, level route.")
    below = Counter()
    for r in rows:
        key = min(r["feet"], key=lambda k: r["feet"][k]["gap"])
        if r["feet"][key]["gap"] < -10:
            below[key] += 1
    deltas = [part["floor_delta_mm"] for row in rows for part in row["feet"].values()]
    return dict(vertices=rows[0]["vertices"], support=feet.support(rows, 10),
                lowest_piece_below_10mm=dict(below), floor_delta_mm=feet.limits(deltas),
                path_m=round(sum(math.dist(a, b) for a, b in zip(roots, roots[1:])), 3))


def compare(paths):
    require(set(paths) == set(CASES) and len({p.resolve() for p in paths.values()}) == len(CASES),
            "Need four separate runs.")
    reference, results = {}, {}
    for case, (lift, vertices) in CASES.items():
        rows = []
        for tick in TICKS:
            data = json.loads((paths[case] / f"p{tick}.json").read_bytes())
            row = measure(data["facts"], tick, lift, vertices)
            require(reference.setdefault(tick, row["digest"]) == row["digest"],
                    f"Simulation changed at tick {tick}.")
            rows.append(row)
        results[case] = summarise(rows)
    return dict(common_ticks=len(reference), runs=results)


def main():
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    parser.add_argument("--commands", action="store_true")
    for case in CASES:
        parser.add_argument("--" + case, type=Path)
    args = vars(parser.parse_args())
    if args.pop("commands"):
        print(commands())
        return
    if None in args.values():
        parser.error("Provide each run directory.")
    try:
        print(json.dumps(compare(args), indent=2))
    except (OSError, KeyError, ValueError, TypeError) as error:
        sys.exit(f"Invalid patrol recording: {error}")


if __name__ == "__main__":
    main()
