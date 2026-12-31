"""Measure both rigid parts of each L_DrdProt foot in the Taris pivot."""
import argparse
from itertools import combinations, pairwise
import json
import math
from pathlib import Path
import re
import sys

import turn_check as turn
from turn_check import require


def number(v):
    return type(v) in (float, int) and math.isfinite(v)


def xyz(v):
    require(isinstance(v, list) and len(v) == 3 and all(map(number, v)), "Invalid world position.")
    return v


def part(probe, origin):
    require(isinstance(probe, dict), "Missing rigid foot piece.")
    low, pivot, centre = (xyz(probe[k]) for k in ("low_m", "pivot_m", "centre_m"))
    floor = probe["floor_m"]
    require(number(floor), "No walkmesh floor at lowest vertex.")
    require(all(math.dist(origin, at) < 1.5 for at in (pivot, low, centre)),
            "Foot does not belong to this character's position.")
    return dict(pivot=pivot, centre=centre, gap=(low[2] - floor) * 1000)


def sample(facts):
    actors = [r for r in facts["characters"]["roster"] if r["id"] == 9]
    require(len(actors) == 1 and actors[0]["who"] == "tar02_droidprot", "Wrong patrol.")
    actor = actors[0]
    probes = [p for p in facts["droid_feet"] if p["id"] == 9]
    require(len(probes) == 1 and probes[0]["model"] == "l_drdprot", "Wrong droid mesh.")
    droid = probes[0]
    count = droid["vertices"]
    require(type(count) is int and count > 0, "Invalid mesh size.")
    root = xyz(actor["soles_m"])
    yaw = actor["legs_yaw"]
    require(number(yaw) and 180 <= yaw <= 360, "Unexpected patrol heading.")
    phase = "idle" if yaw <= 185 else ("turn" if yaw < 357 else "walk")
    feet = {k: part(droid[k], root) for k in ("left", "left_extra", "right", "right_extra")}
    return dict(vertices=count, phase=phase, feet=feet, time=facts["play"]["render_ms"])


def limits(values):
    return [round(choose(values), 2) for choose in (min, max)]


def side_stats(rows, side, band_mm):
    # The lowest vertex can switch at any time. Never use its world XY
    # displacement as a measure of how far the rigid part has travelled.
    primary = [r["feet"][side] for r in rows]
    extra = [r["feet"][side + "_extra"] for r in rows]
    gap = [min(a["gap"], b["gap"]) for a, b in zip(primary, extra)]
    near = [abs(g) <= band_mm for g in gap]
    stable = [i for i in range(len(rows)-1) if near[i] and near[i+1]
              and rows[i+1]["time"] > rows[i]["time"]]

    def displacements(parts, point):
        def step(i):
            return 1000 * math.dist(parts[i][point][:2], parts[i+1][point][:2])
        return round(max(step(i) for i in stable), 2) if stable else None

    return dict(samples=len(rows), gap_mm=limits(gap), primary_mm=limits([p["gap"] for p in primary]),
                extra_mm=limits([p["gap"] for p in extra]),
                below=sum(g < -band_mm for g in gap), above=sum(g > band_mm for g in gap),
                near=sum(near), near_pairs=len(stable),
                peak_xy_pivot_mm=displacements(primary, "pivot"),
                peak_xy_centre_mm=displacements(primary, "centre"),
                peak_xy_extra_mm=displacements(extra, "centre"))


def profile(rows, band_mm):
    require(number(band_mm) and 0 < band_mm <= 100, "Invalid measurement band.")
    require(len(rows) == 66 and len({r["vertices"] for r in rows}) == 1, "Missing frames or changed mesh.")
    times = [r["time"] for r in rows]
    require(all(map(number, times)) and all(a <= b for a, b in pairwise(times)), "Invalid render time.")
    phases = ("idle", "turn", "walk")
    parts = {k: [r for r in rows if r["phase"] == k] for k in phases}
    require(all(len(p) >= 2 for p in parts.values()) and sum(parts.values(), []) == rows,
            "Incomplete or repeated phase.")
    return dict(vertices=rows[0]["vertices"],
                phases={k: {s: side_stats(p, s, band_mm) for s in ("left", "right")}
                        for k, p in parts.items()})


def compare(paths, band_mm):
    require(set(paths) == {"base1", "detail1", "detail2", "base2"} and len(set(paths.values())) == 4,
            "Need four different captures.")
    require(all(not (p / "turn.rgb").samefile(q / "turn.rgb") for p, q in combinations(paths.values(), 2)),
            "Repeated recording.")
    turns, measures = {}, {}
    for key, path in paths.items():
        detailed = key.startswith("detail")
        turns[key] = turn.capture(path, detailed)
        frames = [sample(json.loads((path / f"m{i:03}.json").read_bytes())["facts"]) for i in range(66)]
        measures[key] = profile(frames, band_mm)
    for name in ("base", "detail"):
        require(measures[name+"1"]["vertices"] == measures[name+"2"]["vertices"], "Mesh count changed.")
    added = measures["detail1"]["vertices"] - measures["base1"]["vertices"]
    require(added > 0, "Expected more vertices on the patrol itself.")
    for key, path in paths.items():
        log = (path / "kjk.log").read_text(encoding="utf-8-sig")
        counts = re.findall(r"Spire Light detail l_drdprot kind=Droid added=(\d+)\b", log)
        expected = {str(added)} if key.startswith("detail") else set()
        require(set(counts) == expected, "Patrol vertex change differs from the detail log.")
    return dict(turn=turn.compare(turns), model="l_drdprot", added=added, band_mm=band_mm, runs=measures)


def main():
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    names = ("base1", "detail1", "detail2", "base2")
    for name in names:
        parser.add_argument(name, type=Path)
    parser.add_argument("--band-mm", type=float, default=20)
    options = parser.parse_args()
    paths = {k: getattr(options, k).resolve(strict=True) for k in names}
    print(json.dumps(compare(paths, options.band_mm), indent=2, allow_nan=False))


if __name__ == "__main__":
    try:
        main()
    except (OSError, KeyError, ValueError, TypeError) as exc:
        sys.exit(f"Foot check stopped. {exc}")
