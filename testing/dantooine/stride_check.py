"""Audit consecutive Dantooine leg corrections without recording player files."""
import argparse
from collections import Counter
import itertools
import json
import math
from pathlib import Path
import re
from statistics import median


FRAMES = 210
MODES = {"classic": ("kjk.kotor.classic_rtwp", "GroundNav", "OdysseyNative"),
         "ja": (None, "JaDefault", "JaHybrid")}
BODIES = {"m": "pmbbl", "f": "pfbbl"}
PLANTS = ("on", "collision", "off")


CAMERAS = {"wide": "164.4 137.4 2.67 117 -9 63",
           "backstep": "172.70 142.02 2.21 180 -7 51",
           "stop": "172.78 140.07 2.18 180 -7 51"}


def commands(*, frames=FRAMES, camera="wide"):
    samples = "; ".join(f"dump m{i:03}" for i in range(frames))
    return (f"wait world; tick 375; camera {CAMERAS[camera]}; wait 2500ms; wait 64f; "
            f"dump start; roll gait 60fps; tick run; {samples}; cut; dump finish; quit")


def require(ok, message):
    if not ok:
        raise ValueError(message)


def finite(v):
    return type(v) in (float, int) and math.isfinite(v)


def measure(feet):
    """Report vertical body correction and each ankle's absolute displacement in mm."""
    require(isinstance(feet, dict), "No foot correction.")
    for key in ("moved", "offsets", "tilts"):
        pair = feet.get(key)
        require(isinstance(pair, list) and len(pair) == 2 and all(finite(v) for v in pair),
                "Invalid foot measurement.")
    drop = feet.get("drop")
    require(finite(drop) and 0 <= drop <= 0.25001 and min(feet["moved"]) >= 0
            and max(map(abs, feet["offsets"])) <= 0.30001
            and max(map(abs, feet["tilts"])) <= 30.001, "Correction outside KJK limits.")
    return [1000 * v for v in [drop, *feet["moved"]]]


def check_run(rows, mode, body, plant, *, frames=FRAMES):
    require(plant in PLANTS, "Unknown foot correction mode.")
    poses, timeline, movement = [], {}, []
    prev = None
    for row in rows:
        f, frame = row["facts"], row["frame"]
        sim, pipelines, me = f["sim"], f["pipelines"], f["rtwp"]["me"]
        tick = sim["tick"]
        require(type(frame) is int and type(tick) is int and sim["module"] == "danm14aa"
                and f["scene"]["name"] == f"play {BODIES[body]} in danm14aa"
                and (f["rtwp"]["mode"], me["locomotion"], me["rig"]) == MODES[mode],
                "Wrong module, body or combat mode.")
        require(pipelines["total"] > 0 and pipelines["waiting"] == pipelines["failed"] == 0,
                "Pipelines not ready.")
        require(re.fullmatch(r"[a-f0-9]{64}", sim["hash"]), "Missing simulation hash.")
        if prev is None:
            require(375 <= tick <= 379, "Wrong walk start.")
        else:
            require(frame == prev[0] + 1 and tick - prev[1] in (2, 3), "Gap in capture cadence.")
            elapsed = tick - next(iter(timeline))
            require(abs(elapsed - len(poses) * 125 / 60) <= 1.1, "Clock drift.")
        prev = (frame, tick)
        timeline[tick] = sim["hash"]
        players = [c for c in f["characters"]["roster"] if c["id"] == 0 and c["who"] == "player 0"]
        require(len(players) == 1 and players[0]["alive"] is True, "Missing living player.")
        poses.append(players[0]["legs"])
        feet = players[0]["feet"]
        if plant == "off":
            require(feet is None, "Unexpected correction when disabled.")
        else:
            movement.append(measure(feet))
    require(len(poses) == frames, f"Expected {frames} frames.")
    phases = [(k, len(list(g))) for k, g in itertools.groupby(poses)]
    back, duration = ("BOTH_WALKBACK1", 71) if mode == "ja" else ("BOTH_WALK1", 60)
    require(phases[0][1] <= 3 and [k for k, _ in phases] == ["BOTH_STAND1", "BOTH_WALK1", "BOTH_RUN1",
                                      back, "BOTH_STAND1"]
            and all(abs(n - target) <= 2 for (_, n), target in zip(phases[1:4], (60, 60, duration))),
            "Incomplete gait sequence.")
    summary = {"frames": len(poses), "ticks": [min(timeline), max(timeline)], "legs": dict(Counter(poses))}
    if movement:
        drops, left, right = zip(*movement)
        require(max(left) > 0 and max(right) > 0, "One ankle has no corrections.")
        changes = ((abs(b - a), i, name)
                   for i, (prev_row, row) in enumerate(itertools.pairwise(movement))
                   for name, a, b in (("left", prev_row[1], row[1]), ("right", prev_row[2], row[2])))
        peak, index, side = max(changes, key=lambda change: change[0])
        summary.update(max_drop_mm=round(max(drops), 2), max_ankle_mm=round(max(left + right), 2),
                       median_ankle_mm=round(median(left + right), 2),
                       max_change_mm=round(peak, 2), peak_leg=side,
                       peak_ticks=list(timeline)[index:index + 2])
    return timeline, summary


def snapshots(folder, *, frames=FRAMES, camera="wide"):
    meta = json.loads((folder / "manifest.json").read_bytes())
    require(meta["headless"] is True and meta["script"] == commands(frames=frames, camera=camera), "Wrong capture recipe.")
    for i in range(frames):
        yield json.loads((folder / f"m{i:03}.json").read_bytes())


def compare(records):
    out = {}
    for pair in itertools.combinations(PLANTS, 2):
        a, b = [records[p][0] for p in pair]
        common = set(a).intersection(b)
        require(len(common) >= FRAMES * 0.9, "Too few shared ticks for the simulation check.")
        out["-".join(pair)] = {"shared_ticks": len(common),
                               "hash_mismatches": sum(a[t] != b[t] for t in common)}
    return out


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    cli.add_argument("--root", type=Path, help="directory containing step-scan-MODE-BODY-PLANT folders")
    args = cli.parse_args()
    if args.root is None:
        print(commands())
    else:
        results = {}
        for mode, body in itertools.product(MODES, BODIES):
            key = f"{mode}-{body}"
            records = {p: check_run(snapshots(args.root / f"step-scan-{key}-{p}"), mode, body, p)
                       for p in PLANTS}
            results[key] = {p: records[p][1] for p in PLANTS}
            results[key]["pairs"] = compare(records)
        print(json.dumps(results, indent=2))
        if any(pair["hash_mismatches"] for r in results.values() for pair in r["pairs"].values()):
            raise SystemExit("Simulation hashes differ.")
