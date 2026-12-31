"""Check four continuous recordings of the Taris protocol droid pivot."""
import argparse
from itertools import combinations
import json
import math
from pathlib import Path
import re
import sys


def require(ok, message):
    if not ok:
        raise ValueError(message)


def angle(a, b):
    return abs((a - b + 180) % 360 - 180)


def changes(stream):
    """Visible change around the legs, not a measure of foot placement."""
    last = None
    changed = []
    for _ in range(68):
        frame = stream.read(640 * 360 * 3)
        require(len(frame) == 640 * 360 * 3, "Short RGB frame.")
        roi = b"".join(frame[(y*640 + 254)*3:(y*640 + 370)*3] for y in range(239, 319))
        if last is not None:
            diff = (abs(a-b) for a, b in zip(last, roi))
            changed.append(sum(max(r, g, b) >= 12 for r, g, b in zip(diff, diff, diff)))
        last = roi
    require(not stream.read(1), "Unexpected extra frame.")
    return changed


def visible(counts):
    require(len(counts) == 67, "Missing frame pairs.")
    idle, turn = max(counts[:21]), counts[30:39]
    require(max(turn) > idle, "No visible turn above idle variation.")
    return dict(idle_max=idle, pivot_min=min(turn), pivot_max=max(turn))


def speed(times, angles):
    # Exclude entry and settling at the target. An interval near the end
    # can include time after the angle has already stopped changing.
    require(len(times) == len(angles) and all(math.isfinite(t) for t in times), "Missing render time.")
    require(all(x <= y for x, y in zip(times, times[1:])), "Render clock reversed.")
    rates, durations = [], []
    for i, (a, b) in enumerate(zip(angles, angles[1:])):
        if not (185 < a < 357 and 185 < b < 357):
            continue
        dt = times[i+1] - times[i]
        if dt == 0:
            require(angle(a, b) == 0, "Motion with no render time.")
            continue
        durations.append(dt)
        rates.append(angle(a, b) * 1000 / dt)
    require(len(rates) > 1, "Missing interior of turn.")
    return dict(intervals=len(rates), render_ms=[round(min(durations), 3), round(max(durations), 3)],
                speed_deg_s=[round(min(rates), 2), round(max(rates), 2)])


def motion(rows):
    require(len(rows) == 66, "Need all 66 game samples.")
    ticks, angles, times = {}, [], []
    last_frame = last_tick = -1
    repeated = []
    for row in rows:
        facts = row["facts"]
        sim = facts["sim"]
        tick, digest = sim["tick"], sim["hash"]
        require(sim["module"] == "tar_m02ac" and facts["rtwp"]["mode"] == "kjk.kotor.classic_rtwp"
                and facts["pipelines"]["waiting"] == facts["pipelines"]["failed"] == 0,
                "Unexpected scene or unfinished shaders.")
        require(type(row["frame"]) is int and (last_frame == -1 or row["frame"] == last_frame + 1)
                and type(tick) is int and tick >= last_tick and re.fullmatch("[a-f0-9]{64}", digest),
                "Inconsistent frame sequence.")
        require(ticks.setdefault(tick, digest) == digest, "State changed within a tick.")
        droids = [a for a in facts["characters"]["roster"] if a["id"] == 9]
        require(len(droids) == 1 and droids[0]["who"] == "tar02_droidprot", "Wrong actor.")
        actor = droids[0]
        yaw = actor["legs_yaw"]
        require(math.isfinite(yaw) and actor["legs"] in ("BOTH_STAND1", "BOTH_WALK1"),
                "Unexpected pose.")
        if tick == last_tick:
            repeated.append(angle(yaw, angles[-1]))
        times.append(facts["play"]["render_ms"])
        angles.append(yaw)
        last_tick, last_frame = tick, row["frame"]
    require(min(ticks) == 5040 and max(ticks) >= 5140 and 174 < angle(angles[-1], angles[0]) < 176,
            "Incomplete turn.")
    return ticks, angles, dict(turn_deg=round(angle(angles[-1], angles[0]), 2),
                               same_tick_frames=len(repeated), same_tick_max_deg=round(max(repeated, default=0), 2),
                               **speed(times, angles))


def capture(folder, detailed):
    manifest = json.loads((folder / "manifest.json").read_bytes())
    script = ("wait world; camera 93.58 88.15 1.27 90 -7 46; tick 5040; wait 2500ms; wait 4s; "
              "dump start; roll turn 60fps; tick run; "
              + "".join(f"dump m{i:03}; " for i in range(66)) + "cut; dump finish; quit")
    require(manifest["headless"] is True and manifest["script"] == script, "Wrong command sequence.")
    log = (folder / "kjk.log").read_text(encoding="utf-8-sig")
    detail = re.findall(r"Spire Light detail c_drdprot kind=Droid added=(\d+)\b", log)
    require(set(detail) == ({"347"} if detailed else set()), "Wrong droid detail mode.")
    lines = (folder / "turn.txt").read_text(encoding="ascii").splitlines()
    require(lines == ["640x360", *(str(i*1000//60) for i in range(68))], "Unexpected film timeline.")
    rows = [json.loads((folder / f"m{i:03}.json").read_bytes()) for i in range(66)]
    ticks, angles, stats = motion(rows)
    with (folder / "turn.rgb").open("rb") as stream:
        counts = changes(stream)
    # Pairs 30–38 cover the observed turn. Use each stream's own
    # consecutive images. There are two more raw frames than state dumps.
    return ticks, angles, dict(stats, **visible(counts))


def compare(captures):
    shared = set.intersection(*(set(data[0]) for data in captures.values()))
    require(any(5106 <= tick <= 5121 for tick in shared), "No shared tick during pivot.")
    for (a, (x, _, _)), (b, (y, _, _)) in combinations(captures.items(), 2):
        require(all(x[k] == y[k] for k in x.keys() & y.keys()), f"Simulation mismatch: {a}, {b}.")
    # Same frame index within the recording, regardless of the tick.
    gaps = {a + "/" + b: round(max(map(angle, x[1], y[1])), 2)
            for (a, x), (b, y) in combinations(captures.items(), 2)}
    return dict(shared_ticks=len(shared), samples={k: v[2] for k, v in captures.items()},
                max_frame_gap_deg=gaps)


def main():
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    names = ("base1", "detail1", "detail2", "base2")
    for name in names:
        parser.add_argument(name, type=Path)
    args = parser.parse_args()
    paths = {name: getattr(args, name).resolve(strict=True) for name in names}
    require(len(set(paths.values())) == 4, "Use four independent recordings.")
    require(all(not (p / "turn.rgb").samefile(q / "turn.rgb") for p, q in combinations(paths.values(), 2)),
            "Repeated film file.")
    print(json.dumps(compare({k: capture(p, k.startswith("detail")) for k, p in paths.items()}), indent=2))


if __name__ == "__main__":
    try:
        main()
    except (OSError, KeyError, ValueError, TypeError) as exc:
        sys.exit(f"Turn check stopped. {exc}")
