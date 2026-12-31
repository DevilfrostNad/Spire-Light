"""Audit returning from free camera to the same voiced K1 line."""
import argparse
import json
import math
from pathlib import Path
import re

from speech_check import MODES, SHOTS, number, require, sample


STEPS = {"exit": (0, -4), "near": range(0, -9, -1), "far": range(13)}


def sequence(profile):
    if profile == "exit":
        return {"focus": 2, "closer": 1}
    return {f"d{i}": 2 * 2 ** (step / 4) for i, step in enumerate(STEPS[profile])} | {"clear": None}


def commands(shot, profile):
    delay = 3 if profile == "exit" else 5
    cmd = (f"wait world; tick {shot.ticks[0]}; wait 4s; wait 60f; dump speech; screenshot dialogue; "
           f"ui keys tap F2; wait {delay}s; dump entered; screenshot normal; ui keys tap KeyF; wait 4s; ")
    if profile == "exit":
        cmd += "dump focus; screenshot focused; " + "ui keys tap BracketLeft; wait 20f; " * 3
        cmd += "ui keys tap BracketLeft; wait 30f; dump closer; screenshot near; "
    else:
        key = "BracketLeft" if profile == "near" else "BracketRight"
        for i in range(len(STEPS[profile])):
            if i:
                cmd += f"ui keys tap {key}; "
            cmd += f"wait 24f; dump d{i}; screenshot lens{i}; "
        cmd += "ui keys tap KeyF; wait 2s; dump clear; screenshot repeat; "
    return (cmd + "ui keys tap F2; wait 2500ms; dump back; screenshot dialogue2; "
            "tick run; wait 600ms; dump s7; quit")


def verify(rows, shot, mode, profile, speech):
    start, stop, end = rows["speech"], rows["back"], rows["s7"]
    pose = rows["entered"]["photo"]["shot"]
    require(isinstance(pose, list) and len(pose) == 3 and all(
        isinstance(v, list) and len(v) == 3 and all(map(number, v)) for v in pose[:2])
        and number(pose[2]) and 0 < pose[2] < 180, "Invalid free camera.")
    require(start["camera_frame"] and start["camera_frame"] == stop["camera_frame"],
            "Dialogue framing was not restored.")
    plan = {"entered": None, **sequence(profile)}
    for name in ("speech", *plan, "back", "s7"):
        row = rows[name]
        camera, sim, pipe = row["photo"], row["sim"], row["pipelines"]
        require(camera["native_size"] is True and camera["on"] is (name in plan),
                f"{name}: wrong mode or render size")
        require((camera["shot"] == pose and camera["speed"] == "Stopped") if name in plan
                else camera["shot"] is None, f"{name}: camera moved or did not close")
        distance, expect = camera["focus_m"], plan.get(name)
        require(distance is None if expect is None
                else number(distance) and math.isclose(distance, expect, abs_tol=0.00001),
                f"{name}: incorrect focus")
        if name == "s7":
            require(sim["module"] == shot.module and type(sim["tick"]) is int
                    and sim["tick"] > shot.ticks[0] and re.fullmatch("[a-f0-9]{64}", sim["hash"])
                    and pipe["total"] > 0 and pipe["waiting"] == pipe["failed"] == 0,
                    "Simulation did not resume cleanly.")
            continue
        sample(row, shot, mode, shot.ticks[0], speech)
        require(sim["hash"] == start["sim"]["hash"] and row["dialogue"] == start["dialogue"],
                f"{name}: state or speech changed")
    return dict(tick=shot.ticks[0], resumed=end["sim"]["tick"], distances=len(STEPS[profile]),
                speech=speech, mode=mode, profile=profile)


def read(folder, shot, mode, profile, speech):
    manifest = json.loads((folder / "manifest.json").read_bytes())
    require(manifest["script"] == commands(shot, profile) and manifest["headless"] is True,
            "Unexpected capture recipe.")
    rows = {k: json.loads((folder / (k + ".json")).read_bytes())["facts"]
            for k in ("speech", "entered", *sequence(profile), "back", "s7")}
    return verify(rows, shot, mode, profile, speech)


def compare_strip(folder):
    from PIL import Image, ImageChops
    with Image.open(folder / "dialogue.png") as a, Image.open(folder / "dialogue2.png") as b:
        require(a.size == b.size == (1280, 720), "Expected 720p frames.")
        box = (0, 568, 1280, 720)
        delta = ImageChops.difference(a.crop(box).convert("RGB"), b.crop(box).convert("RGB"))
        require(delta.getbbox() is None, "Subtitle strip differs.")


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    cli.add_argument("scene", choices=SHOTS)
    cli.add_argument("profile", choices=STEPS)
    cli.add_argument("--folder", type=Path, help="Omit to print KJK commands.")
    cli.add_argument("--mode", choices=MODES)
    cli.add_argument("--speech", action="store_true", help="Require Spire speech samples.")
    cli.add_argument("--strip", action="store_true", help="Compare lower 152 rows using Pillow.")
    args = cli.parse_args()
    target = SHOTS[args.scene]
    if args.folder is None:
        if args.strip or args.mode or args.speech:
            cli.error("Verification options require --folder.")
        print(commands(target, args.profile))
    elif not args.mode:
        cli.error("--mode is required with --folder.")
    else:
        try:
            result = read(args.folder, target, args.mode, args.profile, args.speech)
            if args.strip:
                compare_strip(args.folder)
                result["subtitle_strip_equal"] = True
            print(json.dumps(result))
        except (ImportError, OSError, KeyError, TypeError, ValueError) as error:
            cli.error(str(error))
