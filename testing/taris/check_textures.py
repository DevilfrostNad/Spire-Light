"""Compare Taris captures without distributing assets, logs or profiles."""
import argparse
import json
from pathlib import Path
import re
import tomllib

DROID = "ds-k1-2056"
BEAM = "ds-k1-260"
BASE = ("spire-light-full", "spire-light-dantooine-haze")
LAYERS = {"base": (), "droid": (DROID,), "beam": (BEAM,), "db": (DROID, BEAM),
          "bd": (BEAM, DROID), "off": (), "again": (DROID,)}
MED = (
    "wait world; camera 190.12 65.05 1.15 -90 -4 46; tick 125; wait 2s; dump med; screenshot med; "
    "camera 191.90 63.53 1.55 -153 -5 39; wait 1s; screenshot side; "
    "camera 61.22 66.61 1.35 -156 -9 46; wait 1s; dump shop; screenshot shop; quit"
)
DRAIN = (
    "wait world; camera 101.1 89.8 1.41 180 -4 47; tick 80; wait 100f; dump start; screenshot start; "
    "tick 145; wait 6f; dump cast; screenshot cast; tick 172; wait 6f; dump hit; screenshot hit; "
    "tick 255; wait 6f; dump hold; screenshot hold; tick 480; wait 6f; dump finish; screenshot finish; quit"
)
# Classic exercises the visual effect directly, without queuing a combat action.
CLASSIC_BEAM = (
    "wait world; camera 101.1 89.8 1.41 180 -4 47; tick 80; wait 4s; wait 95f; dump s0; screenshot face0; "
    "vfx 2029 sithpatrol022 1.5 player; tick 125; wait 6f; dump s1; screenshot face1; "
    "tick 172; wait 6f; dump s2; screenshot face2; tick 255; wait 6f; dump s3; screenshot face3; "
    "tick 310; wait 6f; dump s4; screenshot repeat; quit"
)
CLASSIC_SHOTS = {"s0": "face0", "s1": "face1", "s2": "face2", "s3": "face3", "s4": "repeat"}
TICKS = {"med": 125, "shop": 125, "start": 80, "cast": 145, "hit": 172, "hold": 255, "finish": 480,
         "s0": 80, "s1": 125, "s2": 172, "s3": 255, "s4": 310}


def require(ok, message):
    if not ok:
        raise ValueError(message)


def profile_order(profile, name):
    require(profile["game"] == "k1", "Expected K1.")
    layers = [layer for layer in profile["layers"] if layer.get("enabled", True)]
    require([layer["kind"] for layer in layers] == ["install"] + ["mod_folder"] * (2 + len(LAYERS[name])),
            "Unexpected active layers.")
    require(tuple(layer["name"] for layer in layers[1:]) == BASE + LAYERS[name], "Check load order.")
    for layer in layers[1:]:
        prefix = "../../App/Mods/" if layer["name"] in BASE else "../Addons/"
        require(layer["path"] == prefix + layer["name"], "Check mod path.")


def validate_scene(f, mode, tick):
    sim, pipes = f["sim"], f["pipelines"]
    require(sim["module"] == "tar_m02ac" and sim["tick"] == tick
            and not sim["script_faults"] and not sim["cap_hits"]
            and re.fullmatch("[0-9a-f]{64}", sim["hash"]), "Wrong scene, tick or simulation error.")
    require(pipes["total"] > 0 and pipes["waiting"] == pipes["failed"] == 0
            and f["ui"]["window"] == [960, 540] and not f["ui"]["refusals"], "Capture not ready.")
    modes = {("advanced", "kjk.kotor.classic_rtwp"): "classic", ("ja", None): "ja"}
    require(modes.get((f["duel"]["rules"], f["rtwp"]["mode"])) == mode, "Wrong combat mode.")


def state(f, label, mode):
    validate_scene(f, mode, TICKS[label])
    roster = f["characters"]["roster"]
    if label in ("med", "shop"):
        slot, tag = (3, "tar02_medicaldrd") if label == "med" else (14, "tar02_shopdroid")
        require(roster[slot]["who"] == tag, "Unexpected droid.")
    else:
        expected_mode = "classic" if label in CLASSIC_SHOTS else "ja"
        require(mode == expected_mode and roster[7]["who"] == "sithpatrol022", "Check beam test or target.")
        fx = f["script_fx"]
        linked = any(s[1][0] == "fx_drain" and s[-1] > 0
                     for v in fx["live"] if v["model"] == "v_drain_dur" for s in v["sprays"])
        if label in ("hit", "cast", "s1", "s2", "s3"):
            require("vfx/v_bem_drainlife" in fx["held"] and linked, "No live Drain Life beam.")
        if label in ("start", "finish", "s0", "s4"):
            require("vfx/v_bem_drainlife" not in fx["held"] and not linked, "Unexpected live beam.")
    return f["sim"]["hash"]


def read_run(folder, profiles, name, mode, drain):
    expected = (profiles / (name + ".toml")).absolute()
    meta = json.loads((folder / "manifest.json").read_bytes())
    if not drain:
        script, labels = MED, ("med", "shop")
    elif mode == "classic":
        script, labels = CLASSIC_BEAM, tuple(CLASSIC_SHOTS)
    else:
        script, labels = DRAIN, ("start", "cast", "hit", "hold", "finish")
    require(meta["headless"] is True and meta["script"] == script
            and Path(meta["mods"]["file"]) == expected, "Wrong script or profile.")
    # Only open user-supplied paths, never a path taken from an untrusted log.
    profile_order(tomllib.loads(expected.read_text(encoding="utf-8-sig")), name)
    hashes = [state(json.loads((folder / (k + ".json")).read_bytes())["facts"], k, mode) for k in labels]
    require(meta["render_adapter"] and meta["git"], "Missing renderer or revision.")
    return meta["render_adapter"], meta["git"], hashes


def frame(path):
    from PIL import Image
    with Image.open(path) as im:
        require(im.format == "PNG" and im.size == (960, 540), "Expected a 960x540 PNG.")
        return im.convert("RGB")


def red_count(image, mode="ja"):
    region = image.crop((300, 253, 630, 310) if mode == "classic" else (300, 180, 630, 260))
    pixels = region.get_flattened_data() if hasattr(region, "get_flattened_data") else region.getdata()
    return sum(r > 160 and r > max(g, b) + 40 for r, g, b in pixels)


def changes(a, b):
    from PIL import ImageChops
    diff = ImageChops.difference(a, b)
    r, g, b = diff.split()
    return sum(ImageChops.lighter(r, ImageChops.lighter(g, b)).histogram()[9:])


def compare(profiles, folders, mode, drain):
    names = tuple(LAYERS)
    if drain:
        names = ("base", "beam", "off") if mode == "classic" else ("base", "beam", "db", "bd", "off")
    require(len(folders) == len(names), "Expected folders in order " + ", ".join(names))
    runs = dict(zip(names, folders, strict=True))
    require(len({p.resolve() for p in folders}) == len(names), "Repeated run.")
    reference = read_run(runs["base"], profiles, "base", mode, drain)
    for name in names[1:]:
        require(read_run(runs[name], profiles, name, mode, drain) == reference,
                f"{name} has a different adapter, revision or simulation state.")
    if drain:
        shots = CLASSIC_SHOTS.values() if mode == "classic" else ("start", "cast", "hit", "finish")
        return {key: {k: red_count(frame(folder / (k + ".png")), mode) for k in shots}
                for key, folder in runs.items()}
    base = frame(runs["base"] / "med.png")
    both = frame(runs["db"] / "med.png")
    return {name: {"vs_base": changes(im, base), "vs_both": changes(im, both)}
            for name, folder in runs.items() for im in [frame(folder / "med.png")]}


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("scene", choices=("classic", "ja", "drain", "classic-beam"))
    parser.add_argument("profiles", type=Path)
    parser.add_argument("folders", type=Path, nargs="+")
    args = parser.parse_args()
    mode = {"drain": "ja", "classic-beam": "classic"}.get(args.scene, args.scene)
    print(json.dumps(compare(args.profiles, args.folders, mode, args.scene != mode), indent=2))
