"""Compare raw K1 gait inputs. Dumps do not record the switch or the final pose blend."""
import argparse
import json
import math
from pathlib import Path
import re


MODES = {"classic": ("kjk.kotor.classic_rtwp", "GroundNav", "OdysseyNative"),
         "ja": (None, "JaDefault", "JaHybrid")}


def require(ok, message):
    if not ok:
        raise ValueError(message)


def number(x):
    return type(x) in (float, int) and math.isfinite(x)


def vector(v):
    return isinstance(v, list) and len(v) == 3 and all(number(x) for x in v)


def index(run, prefix):
    meta = json.loads((run / "manifest.json").read_bytes())
    require(meta["headless"] is True and meta["render_adapter"] and meta["git"] and meta["run"]
            and isinstance(meta["script"], str),
            "Missing renderer, build or run identity")
    pattern = re.compile(rf"{prefix}[0-9]+")
    names = [m[1] for cmd in meta["script"].split(";")
             if (m := re.fullmatch(rf"dump\s+({pattern.pattern})", cmd.strip()))]
    require(len(names) >= 3 and names == [f"{prefix}{i:03d}" for i in range(len(names))],
            f"Expected consecutive dumps from {prefix}000 in manifest")
    files = {f.stem for f in run.glob(f"{prefix}*.json") if pattern.fullmatch(f.stem)}
    require(files == set(names), "Missing or unexpected numbered dumps")
    return meta, names


def sample(path, mode, module):
    shot = json.loads(path.read_bytes())
    f = shot["facts"]
    sim, rt, pipes = f["sim"], f["rtwp"], f["pipelines"]
    me, tick = rt["me"], sim["tick"]
    require(type(tick) is int and tick >= 0 and tick == rt["tick"] and sim["source"] == "live"
            and sim["module"] == module and re.fullmatch("[0-9a-f]{64}", sim["hash"])
            and sim["script_faults"] == [] and sim["cap_hits"] == sim["dropped_ms"] == 0,
            "Invalid simulation or missing ticks")
    require(pipes["total"] > 0 and pipes["waiting"] == pipes["failed"] == 0, "Renderer not ready")
    require((rt["mode"], me["locomotion"], me["rig"]) == MODES[mode], "Unexpected combat mode")
    heroes = [p for p in f["characters"]["roster"] if p["id"] == me["entity"]]
    require(me["entity"] == 0 and len(heroes) == 1 and heroes[0]["who"] == "player 0"
            and heroes[0]["alive"] is True, "Missing or ambiguous living player")
    player = heroes[0]
    hp = {key: obj["hp"] for key, obj in (("me", me), ("player", player)) if "hp" in obj}
    require(all(number(h) and h > 0 for h in hp.values()), "Invalid HP")
    camera = f["camera_frame"]
    require(vector(me["pos"]) and vector(player["soles_m"]) and vector(camera["camera_at"])
            and vector(camera["view"]) and number(camera["fov"]), "Invalid position or camera")
    gait = player["clip"]["gait"]
    require(isinstance(gait, dict) and all(re.fullmatch(r"[a-zA-Z0-9_]{1,48}", name)
            and number(w) and 0 < w <= 1 for name, w in gait.items())
            and sum(gait.values()) <= 1.00001, "Invalid gait")
    legs, torso = player["legs"], player["torso"]
    require(legs and torso and (gait or (mode == "ja" and legs in ("BOTH_WALKBACK1", "BOTH_RUNBACK1"))),
            "Missing native gait outside JA backpedal")
    drawn = rt["anim"]["drawn"]
    require(isinstance(drawn, list) and len(drawn) == len(gait)
            and {d["clip"]: d["weight"] for d in drawn} == gait, "Drawn clips differ from gait")
    return dict(tick=tick, hash=sim["hash"], scene=f["scene"]["name"], camera=camera,
                position=me["pos"], soles=player["soles_m"], hp=hp, legs=legs, torso=torso,
                order=[d["clip"] for d in drawn]), gait


def check(off, on, mode, *, module="danm14aa", prefix="m", allow_no_overlap=False, weight_tolerance=0):
    require(re.fullmatch(r"[A-Za-z][A-Za-z_0-9]*", prefix), "Invalid dump prefix")
    require(number(weight_tolerance) and 0 <= weight_tolerance <= 0.01,
            "Weight tolerance must be between 0 and 0.01")
    left, names = index(off, prefix)
    right, other = index(on, prefix)
    require(left["run"] != right["run"], "Expected two independent recordings")
    require(names == other and left["script"] == right["script"] and left["git"] == right["git"],
            "Different scripts or engine revisions")
    rows, overlap = [], []
    max_delta = 0
    ready = False
    for name in names:
        try:
            a, before = sample(off / f"{name}.json", mode, module)
            b, after = sample(on / f"{name}.json", mode, module)
            for key, value in a.items():
                require(value == b[key], f"{key} differs between runs")
            delta = max((abs(w - after[k]) for k, w in before.items()), default=0)
            require(delta <= weight_tolerance, f"Weight difference {delta:.8g} exceeds tolerance")
            max_delta = max(max_delta, delta)
            tick = a["tick"]
            require(not rows or tick > rows[-1]["tick"], "Non-increasing simulation tick")
        except (KeyError, TypeError, ValueError, IndexError) as exc:
            raise ValueError(f"{name}: {exc}") from exc
        if not rows:
            scene, start = a["scene"], a["position"]
        require(a["scene"] == scene and scene, f"{name}: scene changed")
        if not before or (mode == "ja" and a["legs"] in ("BOTH_WALKBACK1", "BOTH_RUNBACK1")):
            ready = False
        elif len(before) == 1 and 1 in before.values() and 1 in after.values():
            ready = True
        if len(before) >= 3:
            require(ready, f"{name}: no full native pose before overlap")
            overlap.append(tick)
        rows.append(dict(tick=tick, legs=a["legs"], off=before, on=after,
                         moved=a["position"] != start, hp_checked=bool(a["hp"])))
    require(any(r["moved"] for r in rows) and {"BOTH_WALK1", "BOTH_RUN1"} <= {r["legs"] for r in rows}
            and {"walk", "run"} <= {clip for r in rows for clip in r["off"]},
            "No moving walk and run sequence")
    require(overlap or allow_no_overlap, "No three-way overlap after full native gait")
    return dict(result="matched_overlap" if overlap else "no_overlap", mode=mode, module=module,
                scene=scene, frames=len(rows), overlap_ticks=overlap, max_weight_delta=max_delta,
                weight_tolerance=weight_tolerance, correction_verified=False, samples=rows)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("off", type=Path)
    parser.add_argument("on", type=Path)
    parser.add_argument("--mode", choices=MODES, required=True)
    parser.add_argument("--module", default="danm14aa")
    parser.add_argument("--prefix", default="m")
    parser.add_argument("--weight-tolerance", type=float, default=0)
    parser.add_argument("--allow-no-overlap", action="store_true",
                        help="report no_overlap if the raw inputs match but no three clips overlap")
    try:
        print(json.dumps(check(**vars(parser.parse_args())), indent=2))
    except (ValueError, KeyError, TypeError, IndexError, OSError) as exc:
        parser.error(str(exc))


if __name__ == "__main__":
    main()
