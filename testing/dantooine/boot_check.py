"""Cross-check K1 sole proxies against weighted foot vertices on the same frames."""
import argparse
from collections import Counter
import json
from pathlib import Path
import re

from contact_check import feet, mm, read_contact, shared_ticks
from stride_check import BODIES, FRAMES, MODES, check_run, finite, require, snapshots


SIDES = ("left", "right")
FLOORS = ("drawn", "collision")


def gap(sample, vertices):
    count, below, lowest = sample["traced"], sample["below_10mm"], sample["min_gap_m"]
    require(type(count) is int and type(below) is int and 0 <= below <= count <= vertices,
            "Invalid vertex counts.")
    if not count:
        require(lowest is None, "A missing floor cannot have a gap.")
    else:
        require(finite(lowest) and -0.401 <= lowest <= 0.801, "Invalid probe range.")
        require((below > 0) == (lowest < -0.01) or abs(lowest + 0.01) < 1e-8,
                "Depth and penetration count disagree.")
    return lowest if count == vertices else None


def measure(row, body, plant, expected):
    sample = row["facts"].get("spire_boot_contact")
    require(isinstance(sample, dict) and type(sample["id"]) is int and sample["id"] == 0
            and sample["model"] == BODIES[body], "Missing hero boot measurement.")
    proxy = read_contact(feet(row), plant)["after"]
    for index, key in enumerate(SIDES):
        side = sample[key]
        count = side["vertices"]
        require(type(count) is int and 0 < count <= 4096 and expected.setdefault(key, count) == count,
                "Foot vertex set size changed.")
        for floor in FLOORS:
            low = gap(side[floor], count)
            yield floor, key, min(proxy[index]["gaps"]), low


def summarize(rows):
    # A missing floor under even one vertex can hide the actual minimum.
    complete = [r for r in rows if r[-1] is not None]
    result = dict(positions=len(rows), incomplete=len(rows) - len(complete))
    if not complete:
        return result
    flags = Counter((proxy < -0.01, low < -0.01) for _, _, proxy, low in complete)
    tick, side, proxy, low = min(complete, key=lambda x: x[-1])
    return dict(result, both=flags[True, True], proxy_only=flags[True, False],
                vertices_only=flags[False, True], neither=flags[False, False],
                worst=dict(tick=tick, side=side, vertices_mm=mm(low), proxy_mm=mm(proxy)))


def evaluate(control, probe, mode, body, plant):
    return measurements(control, probe, mode, body, plant)[0]


def measurements(control, probe, mode, body, plant):
    require(plant in ("on", "collision"), "Invalid plant selection.")
    vertices = {}
    records = {floor: [] for floor in FLOORS}
    phases = {floor: {} for floor in FLOORS}

    def checked(rows, enabled):
        for row in rows:
            sim = row["facts"]["sim"]
            require(sim["source"] == "live" and sim["step_async"] is False
                    and sim["script_faults"] == [] and sim["cap_hits"] == sim["dropped_ms"] == 0,
                    "Expected live synchronous steps without script or clock problems.")
            if enabled:
                hero, = (c for c in row["facts"]["characters"]["roster"]
                         if c["id"] == 0 and c["who"] == "player 0")
                for floor, side, proxy, low in measure(row, body, plant, vertices):
                    observation = (sim["tick"], side, proxy, low)
                    records[floor].append(observation)
                    phases[floor].setdefault(hero["legs"], []).append(observation)
            else:
                require("spire_boot_contact" not in row["facts"], "Probe was on in the control.")
                read_contact(feet(row), plant)
            yield row

    c, _ = check_run(checked(control, False), mode, body, plant)
    t, _ = check_run(checked(probe, True), mode, body, plant)
    common = shared_ticks(c, t)
    require(len(common) == FRAMES, "The two recordings must cover exactly the same ticks.")
    # Both proxies use the solver's selected floor, even when comparing
    # against vertices measured relative to the other surface.
    report = dict(shared_ticks=len(common), vertices=vertices,
                  proxy_floor="drawn" if plant == "on" else "collision",
                  surfaces={k: summarize(v) for k, v in records.items()},
                  by_clip={k: {clip: summarize(group) for clip, group in clips.items()}
                           for k, clips in phases.items()})
    return report, t, records["drawn"]


def compare_floors(on, collision):
    """Match the same boot at the same tick, both relative to the drawn floor."""
    def index(rows):
        result = {(tick, side): low for tick, side, _, low in rows}
        require(len(result) == len(rows), "Repeated foot measurement.")
        return result

    a, b = index(on), index(collision)
    require(a.keys() == b.keys(), "Different foot measurements.")
    keys = [k for k in a if a[k] is not None and b[k] is not None]
    require(keys, "No common foot measurements.")

    def stats(record):
        return dict(below=sum(record[k] < -0.01 for k in keys),
                    above=sum(record[k] > 0.01 for k in keys),
                    min_mm=mm(min(record[k] for k in keys)))

    return dict(common=len(keys), excluded=len(a) - len(keys), on=stats(a), collision=stats(b))


def compare_plants(runs, mode, body):
    normal, clock, drawn = measurements(*runs["on"], mode, body, "on")
    other, second, collision = measurements(*runs["collision"], mode, body, "collision")
    require(clock == second and normal["vertices"] == other["vertices"],
            "Simulation or vertex counts changed across plant modes.")
    return dict(on=normal, collision=other, paired_drawn=compare_floors(drawn, collision))


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    cli.add_argument("--root", type=Path, required=True)
    cli.add_argument("--plant", choices=("on", "collision", "both"), default="on")
    cli.add_argument("--series", default="", help="Optional directory label before boot-control and boot-probe.")
    args = cli.parse_args()
    if args.series and not re.fullmatch(r"[a-zA-Z0-9_-]+", args.series):
        cli.error("Use a single series label.")
    prefix = args.series + "-" if args.series else ""
    reports = {}
    for mode in MODES:
        for body in BODIES:
            name = f"{mode}-{body}-{args.plant}"
            plants = ("on", "collision") if args.plant == "both" else (args.plant,)
            runs = {plant: tuple(snapshots(args.root / f"{prefix}boot-{kind}-{mode}-{body}-{plant}")
                                 for kind in ("control", "probe")) for plant in plants}
            if args.plant == "both":
                reports[name] = compare_plants(runs, mode, body)
            else:
                reports[name] = evaluate(*runs[args.plant], mode, body, args.plant)
    print(json.dumps(reports, indent=2))
