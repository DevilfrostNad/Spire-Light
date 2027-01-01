"""Pair synchronous boot captures and measure the effect of ankle correction."""
import argparse
from itertools import pairwise
import json
import math
from pathlib import Path

from boot_check import FLOORS, SIDES, measure
from contact_check import feet, mm, point
from stride_check import BODIES, CAMERAS, MODES, check_run, commands, finite, require, snapshots


BACK, REST = "BOTH_WALKBACK1", "BOTH_STAND1"


def bones(sample):
    hip, knee, ankle = [point(sample[name]) for name in ("hip", "knee", "ankle")]
    a, b = math.dist(hip, knee), math.dist(knee, ankle)
    require(0.1 < a < 1 and 0.1 < b < 1, "Invalid leg lengths.")
    return a, b


def scan(rows, mode, body, plant, limit):
    enabled = mode == "ja" and plant == "on" and limit > 0
    history, vertices = [], {}

    def checked():
        last = None
        for row in rows:
            facts = row["facts"]
            sim = facts["sim"]
            require(sim["source"] == "live" and sim["step_async"] is False
                    and sim["script_faults"] == [] and sim["cap_hits"] == sim["dropped_ms"] == 0,
                    "Expected synchronous live simulation.")
            hero, = (c for c in facts["characters"]["roster"] if c["id"] == 0 and c["who"] == "player 0")
            tick, clip = sim["tick"], hero["legs"]
            if clip == BACK:
                last = tick
            gaps = {(floor, side): low for floor, side, _, low in measure(row, body, plant, vertices)}
            c = feet(row)["contact"]
            share, rise, points = (c[k] for k in ("spire_step", "spire_rise", "spire_points"))
            require(finite(share) and 0 <= share <= 1, "Invalid backstep weight.")
            require(isinstance(points, list) and len(points) == 2 and
                    all(type(n) is int and 0 <= n <= vertices[side] for side, n in zip(SIDES, points))
                    and (not history or history[0]["points"] == points), "Invalid ankle envelope.")
            if limit == 0 or plant != "on":
                require(points == [0, 0], "Unexpected envelope in a disabled run.")
            if enabled:
                require(min(points) >= 3, "Missing ankle envelope.")
            if not enabled or last is None:
                require(share == 0, "Backstep enabled in the wrong clip or mode.")
            elif clip == BACK:
                require(share == 1, "Missing backstep weight.")
            else:
                # A 250 ms fade plus one tick for interpolation at clip boundaries.
                require(clip == REST and share <= history[-1]["share"]
                        and (tick - last <= 33 or not share), "Unexpected backstep fade.")
            require(isinstance(rise, list) and len(rise) == 2 and
                    all(finite(z) and 0 <= z <= limit * share * 0.001 + 1e-8
                        and (share or z == 0) for z in rise), "Rise outside the selected limit.")
            for a, b in zip(c["before"], c["after"], strict=True):
                require(math.dist(point(a["hip"]), point(b["hip"])) < 0.0002 and
                        max(abs(u - v) for u, v in zip(bones(a), bones(b))) < 0.0002,
                        "Hip or leg lengths changed during planting.")
            history.append(dict(tick=tick, clip=clip, share=share, rise=rise, points=points,
                                before=c["before"], after=c["after"], root=c["root_z"], gaps=gaps))
            yield row

    clock, _ = check_run(checked(), mode, body, plant)
    if enabled:
        require(any(max(r["rise"]) > 0 for r in history), "Correction never engaged.")
    return clock, vertices, history


def surface(pairs, floor):
    counts = dict(missing=0, baseline_deep=0, trial_deep=0, new_deep=0, new_high=0, recovered=0)
    common = []
    for a, b in pairs:
        for side in SIDES:
            x, y = a["gaps"][floor, side], b["gaps"][floor, side]
            if x is None or y is None:
                counts["missing"] += 1
                continue
            common.append((x, y))
            counts["baseline_deep"] += x < -0.01
            counts["trial_deep"] += y < -0.01
            counts["new_deep"] += x >= -0.01 > y
            counts["new_high"] += x <= 0.01 < y
            counts["recovered"] += x < -0.01 <= y <= 0.01
    require(common, "No shared floor observations.")
    return dict(counts, measured=len(common), baseline_min_mm=mm(min(x for x, _ in common)),
                trial_min_mm=mm(min(y for _, y in common)))


def motion(pairs):
    def peak(a, b, segment, joint, axes=3):
        return max(math.dist(x[joint][:axes], y[joint][:axes])
                   for x, y in zip(a[segment], b[segment], strict=True))

    def stride(index, joint):
        return mm(max(peak(a[index], b[index], "after", joint) for a, b in pairwise(pairs)))

    return dict(max_target_mm=mm(max(max(b["rise"]) for _, b in pairs)),
                root_delta_mm=mm(max(abs(a["root"] - b["root"]) for a, b in pairs)),
                before_ankle_delta_mm=mm(max(peak(a, b, "before", "ankle") for a, b in pairs)),
                after_ankle_xy_delta_mm=mm(max(peak(a, b, "after", "ankle", 2) for a, b in pairs)),
                knee_delta_mm=mm(max(peak(a, b, "after", "knee") for a, b in pairs)),
                knee_step_mm=[stride(i, "knee") for i in range(2)],
                ankle_step_mm=[stride(i, "ankle") for i in range(2)])


def compare(control, trial, mode, body, plant, limit):
    require(type(limit) is int and 1 <= limit <= 32 and plant in ("on", "collision"),
            "Choose a backstep cap between 1 and 32 mm and a supported floor.")
    clock, vertices, base = scan(control, mode, body, plant, 0)
    other, sizes, test = scan(trial, mode, body, plant, limit)
    require(clock == other and vertices == sizes, "Different ticks, hashes or vertex counts.")
    pairs = list(zip(base, test, strict=True))
    require(all(a["tick"] == b["tick"] and a["clip"] == b["clip"] for a, b in pairs),
            "Mismatched animation timing.")
    groups = {"all": pairs}
    if mode == "ja":
        back = [i for i, (a, _) in enumerate(pairs) if a["clip"] == BACK]
        groups["backstep"] = pairs[back[0]:back[-1] + 1]
        groups["stop"] = pairs[back[-1] + 1:]
    result = {}
    for key, group in groups.items():
        result[key] = dict(motion=motion(group), targeted=sum(z > 0 for _, b in group for z in b["rise"]),
                           **{floor: surface(group, floor) for floor in FLOORS})
    return dict(mode=mode, model=BODIES[body], plant=plant, cap_mm=limit, shared_ticks=len(clock),
                vertices=vertices, rigid_points=test[0]["points"], groups=result)


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    cli.add_argument("control", type=Path, nargs="?")
    cli.add_argument("trial", type=Path, nargs="?")
    cli.add_argument("--camera", choices=CAMERAS, default="wide")
    cli.add_argument("--commands", action="store_true", help="Print the capture recipe only")
    cli.add_argument("--body", choices=BODIES)
    cli.add_argument("--mode", choices=MODES, default="ja")
    cli.add_argument("--plant", choices=("on", "collision"), default="on")
    cli.add_argument("--cap", type=int, help="Positive trial cap in millimetres")
    args = cli.parse_args()
    if args.commands:
        if args.control or args.trial or args.cap is not None or args.body:
            cli.error("Use --commands with --camera only.")
        print(commands(camera=args.camera))
    elif not (args.control and args.trial and args.body and args.cap is not None):
        cli.error("Specify both capture directories, --body and --cap.")
    else:
        print(json.dumps(compare(snapshots(args.control, camera=args.camera),
                                 snapshots(args.trial, camera=args.camera),
                                 args.mode, args.body, args.plant, args.cap), indent=2))
