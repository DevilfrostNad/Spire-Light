"""Print a KJK capture script or compare two local PFHC01 runs on Taris."""
import argparse
import json
from pathlib import Path
import re

CAMERA = {"classic": "188.055038 79.623955 1.55 90 0 31",
          "ja": "188.935038 80.303955 1.57 180 0 32"}
MODES = {"classic": ("kjk.kotor.classic_rtwp", "GroundNav", "OdysseyNative"),
         "ja": (None, "JaDefault", "JaHybrid")}
TICKS = (140, 280, 298, 303, *range(305, 316), 317, 320, 324, 330)
# Image coordinates, not anatomical left/right. Windows include the motion
# of the head across the blink. Counts are not an estimate of eyelid area.
WINDOWS = {"classic": ((350, 176, 435, 264), (455, 176, 540, 264), (370, 284, 514, 390)),
           "ja": ((414, 248, 482, 323), (496, 248, 564, 323), (431, 337, 557, 405))}
TRACE = re.compile(r"\bSpire Light eyelids pfhc01 clip=pause1 node=(eyellid|eyerlid) "
                   r"changed=(\d+)/(\d+)\b", re.I)


def require(ok, msg):
    if not ok:
        raise ValueError(msg)


def commands(mode):
    cmd = f"wait world; tick 140; camera {CAMERA[mode]}; wait 10s; wait 90f; "
    for t in TICKS:
        if t != TICKS[0]:
            cmd += f"tick {t}; wait 9f; "
        cmd += f"dump d{t}; screenshot b{t}; "
    return cmd + "wait 24f; screenshot repeat; quit"


def evidence(log, enabled):
    sides = set()
    for node, changed, total in TRACE.findall(log):
        require(enabled and 0 <= int(changed) <= int(total), "Unexpected eyelid trace")
        if int(changed):
            sides.add(node.lower())
    if enabled:
        require(sides == {"eyellid", "eyerlid"}, "Missing edited keys on one or both eyelids")


def sample(f, mode, tick):
    sim, rt, pipe = f["sim"], f["rtwp"], f["pipelines"]
    require(sim["tick"] == tick and sim["module"] == "tar_m02ac"
            and re.fullmatch("[a-f0-9]{64}", sim["hash"]), "Wrong scene or tick")
    require(not sim["script_faults"] and not sim["cap_hits"] and not f["ui"]["refusals"],
            "Simulation or UI failure")
    require(pipe["total"] > 0 and not pipe["failed"] and not pipe["waiting"], "Unready shaders")
    require((rt["mode"], rt["me"]["locomotion"], rt["me"]["rig"]) == MODES[mode], "Combat mode")
    require(not f["wardrobe"]["loading"] and f["wardrobe"]["wears"][0] ==
            'pfbal pfhc01 None Some("pfbal01") None', "Not the neutral PFHC01 appearance")
    actor = f["characters"]["roster"][0]
    require(actor["id"] == 0 and actor["head_yaw"] == actor["head_pitch"] == 0
            and actor["clip"]["gait"] == {"pause1": 1.0} and not actor["clip"]["acted"],
            "Unexpected idle pose")
    return (sim["hash"], f["camera_frame"], f["lighting"]["active"], f["render_adapter"])


def compare(mode, off, on):
    from PIL import Image, ImageChops

    def read(folder, name):
        with Image.open(folder / (name + ".png")) as im:
            require(im.format == "PNG" and im.size == (1280, 720) and im.mode in ("RGB", "RGBA"),
                    "Expected a 720p RGB screenshot")
            return im.convert("RGB")

    def counts(a, b):
        r, g, blue = ImageChops.difference(a, b).split()
        peak = ImageChops.lighter(ImageChops.lighter(r, g), blue)
        return [sum(peak.crop(box).histogram()[9:]) for box in WINDOWS[mode]]

    configs = []
    for folder in (off, on):
        m = json.loads((folder / "manifest.json").read_bytes())
        require(m["script"] == commands(mode) and m["headless"] and m["git"], "Capture recipe mismatch")
        configs.append((m["git"], m["mods"], m["render_adapter"]))
        evidence((folder / "kjk.log").read_text(encoding="utf-8-sig"), folder == on)
    require(off.resolve() != on.resolve() and configs[0] == configs[1], "Different capture settings")
    results = {}
    for tick in TICKS:
        states = [sample(json.loads((p / f"d{tick}.json").read_bytes())["facts"], mode, tick)
                  for p in (off, on)]
        require(states[0] == states[1], f"Mismatched scene at {tick}")
        pair = [read(p, f"b{tick}") for p in (off, on)]
        results[tick] = counts(*pair)
    repeat = [counts(frame, read(p, "repeat")) for frame, p in zip(pair, (off, on))]
    return {"mode": mode, "windows": ["left", "right", "lower_face"],
            "rgb_delta_gt8": results, "repeat_off_on": repeat}


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    cli.add_argument("mode", choices=CAMERA)
    cli.add_argument("captures", nargs="*", type=Path)
    args = cli.parse_args()
    if not args.captures:
        print(commands(args.mode))
    elif len(args.captures) == 2:
        print(json.dumps(compare(args.mode, *args.captures)))
    else:
        cli.error("Supply both log folders in off, on order.")
