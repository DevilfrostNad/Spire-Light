"""Cross-check a K1 contact probe against the same executable with diagnostics off."""
import argparse
from itertools import pairwise
import json
import math
from pathlib import Path
from statistics import median

from stride_check import BODIES, FRAMES, MODES, check_run, finite, require, snapshots


def point(p):
    require(isinstance(p, list) and len(p) == 3 and all(finite(v) for v in p), "Invalid contact point.")
    return p


def check_sample(s):
    require(isinstance(s, dict), "Missing ankle sample.")
    ankle = point(s["ankle"])
    sole, heights = s["sole"], s["floor"]
    require(isinstance(sole, list) and isinstance(heights, list)
            and len(sole) == len(heights) == 3, "Incomplete heel, centre or toe.")
    heel, centre, toe = map(point, sole)
    require(all(finite(z) for z in heights), "Untraced floor under a foot.")
    require(0.1 < math.dist(heel, toe) < 0.5
            and math.dist(centre, [(a + b) / 2 for a, b in zip(heel, toe)]) < 0.0001,
            "Inconsistent sole geometry.")
    return {"ankle": ankle, "centre": centre, "gaps": [p[2] - z for p, z in zip(sole, heights)]}


def feet(row):
    return next(c for c in row["facts"]["characters"]["roster"] if c["id"] == 0
                and c["who"] == "player 0")["feet"]


def read_contact(f, plant):
    sample = f.get("contact")
    require(isinstance(sample, dict) and sample["drawn"] is (plant == "on"), "Wrong surface selection.")
    require(finite(sample["root_z"]) and finite(sample["ground"]), "Missing root or ground.")
    result = {"ground": sample["ground"], "root_z": sample["root_z"]}
    for phase in ("before", "after"):
        require(isinstance(sample[phase], list) and len(sample[phase]) == 2, "Expected two legs.")
        result[phase] = [check_sample(s) for s in sample[phase]]
    for i, displacement in enumerate(f["moved"]):
        distance = math.dist(result["before"][i]["ankle"], result["after"][i]["ankle"])
        require(abs(distance - displacement) < 0.0002, "Ankle distance differs from the solver.")
    return result


def mm(metres):
    return round(metres * 1000, 2)


def drift(pairs):
    return mm(max(math.dist(a[i]["centre"][:2], b[i]["centre"][:2])
                  for a, b in pairwise(pairs) for i in (0, 1)))


def stats(samples, phase):
    # This is a geometric proxy. In particular a lifted foot has no reason
    # to be in contact. The last 12 frames may still include a transition.
    pairs = [s[phase] for s in samples]
    lowest = [min(foot["gaps"]) for pair in pairs for foot in pair]
    idle = pairs[-12:]
    return dict(min_gap_mm=mm(min(lowest)), feet_below_10mm=sum(g < -0.01 for g in lowest),
                stop_max_xy_step_mm=drift(idle),
                stop_median_min_gap_mm=mm(median(min(s["gaps"]) for pair in idle for s in pair)))


def peak(samples, ticks, summary):
    first, last = summary["peak_ticks"]
    side = ("left", "right").index(summary["peak_leg"])
    a, b = [samples[ticks.index(tick)] for tick in (first, last)]
    out = {"ticks": [first, last], "leg": summary["peak_leg"], "correction_mm": summary["max_change_mm"],
           "ground_dz_mm": mm(b["ground"] - a["ground"]), "root_dz_mm": mm(b["root_z"] - a["root_z"])}
    for phase in ("before", "after"):
        u, v = a[phase][side], b[phase][side]
        out[phase] = dict(ankle_dz_mm=mm(v["ankle"][2] - u["ankle"][2]),
                          sole_dz_mm=mm(v["centre"][2] - u["centre"][2]),
                          xy_step_mm=mm(math.dist(u["centre"][:2], v["centre"][:2])),
                          min_gaps_mm=[mm(min(s["gaps"])) for s in (u, v)])
    return out


def shared_ticks(c, t):
    common = set(c) & set(t)
    require(len(common) >= 0.9 * FRAMES and all(c[k] == t[k] for k in common),
            "Simulation differs or too few shared ticks.")
    return common


def evaluate(control, measured, mode, body, plant):
    require(plant in ("on", "collision"), "The off mode has no leg solver.")
    c, _ = check_run(control_capture(control), mode, body, plant)
    rows = list(measured)
    t, summary = check_run(rows, mode, body, plant)
    common = shared_ticks(c, t)
    samples = [read_contact(feet(row), plant) for row in rows]
    return {"shared_ticks": len(common), "peak": peak(samples, list(t), summary),
            **{phase: stats(samples, phase) for phase in ("before", "after")}}


HOLD = 320


def settle(control, measured, body):
    """Compare the JA stop against a 90-frame window after the blend."""
    c, _ = check_run(control_capture(control), "ja", body, "on")
    rows = list(measured)
    t, _ = check_run(rows, "ja", body, "on", frames=HOLD)
    common = shared_ticks(c, t)
    poses = [read_contact(feet(row), "on")["after"] for row in rows]
    return dict(shared_ticks=len(common), stop_max_xy_step_mm=drift(poses[FRAMES-12:FRAMES]),
                settled_max_xy_step_mm=drift(poses[-90:]))


def control_capture(rows):
    for row in rows:
        require(isinstance(feet(row), dict) and "contact" not in feet(row), "Probe enabled during control.")
        yield row


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    cli.add_argument("--root", type=Path, required=True)
    cli.add_argument("--plant", choices=("on", "collision"), default="on")
    cli.add_argument("--hold", action="store_true", help="compare two 320-frame JA traces with the short controls")
    args = cli.parse_args()
    if args.hold and args.plant != "on":
        cli.error("--hold requires visible surface sampling")
    reports = {}
    if args.hold:
        for body in BODIES:
            name = f"ja-{body}-on"
            reports[name] = settle(snapshots(args.root / f"sole-control-{name}"),
                                   snapshots(args.root / f"sole-hold-{name}", frames=HOLD), body)
    else:
        for mode in MODES:
            for body in BODIES:
                name = f"{mode}-{body}-{args.plant}"
                reports[name] = evaluate(snapshots(args.root / f"sole-control-{name}"),
                                         snapshots(args.root / f"sole-probe-{name}"), mode, body, args.plant)
    print(json.dumps(reports, indent=2))
