"""Compare two existing PFHC01 captures from KJK without starting the game.

Run alignment_check.py dark classic BASE EFFIX for the Endar Spire dialogue
or alignment_check.py hud ja BASE EFFIX for the Taris portrait. Each argument
names the log directory containing manifest.json. Only HUD runs measure pixels.
"""
import argparse
import json
import math
from pathlib import Path, PureWindowsPath
import re

from PIL import Image, ImageChops


SCENES = {"dark": ("end_m01aa", 4110), "hud": ("tar_m02ac", 140)}
MODES = {"classic": ("kjk.kotor.classic_rtwp", "GroundNav", "OdysseyNative"),
         "ja": (None, "JaDefault", "JaHybrid")}
LEVELS = (40, 30, 20, 10, 50)
HEADS = (None, "pfhc01d1", "pfhc01d2", "pfhc01d3", "pfhc01d", None)
PORTRAIT = (1192, 641, 1239, 707)  # Pillow excludes the right and bottom edges.
SIZE = (1280, 720)


class Mismatch(ValueError):
    """A failed comparison, with no machine-specific data in its message."""


def require(ok, message):
    if not ok:
        raise Mismatch(message)


def commands(scene):
    start = SCENES[scene][1]
    script = f"wait world; tick {start}; wait 4s; wait 100f; dump s0; screenshot face0; "
    for i, level in enumerate(LEVELS, 1):
        image = "repeat" if i == len(LEVELS) else f"face{i}"
        script += (f"alignment {level}; tick {start + 15*i}; wait 85f; "
                   f"dump s{i}; screenshot {image}; ")
    return script + "quit"


def sample(facts, scene, mode, i):
    module, start = SCENES[scene]
    sim, rtwp, pipe = facts["sim"], facts["rtwp"], facts["pipelines"]
    require(sim["module"] == module and sim["tick"] == start + 15*i
            and re.fullmatch("[a-f0-9]{64}", sim["hash"]), f"s{i} wrong module, tick or hash")
    require(not sim["script_faults"] and not sim["cap_hits"] and not facts["ui"]["refusals"],
            f"s{i} script fault, simulation limit or UI refusal")
    me = rtwp["me"]
    require((rtwp["mode"], me["locomotion"], me["rig"]) == MODES[mode], f"s{i} wrong combat mode")
    require(pipe["total"] > 0 and pipe["failed"] == pipe["waiting"] == 0, f"s{i} pipelines not ready")
    camera = facts["camera_frame"]
    for key in ("camera_at", "view"):
        require(len(camera[key]) == 3 and all(math.isfinite(x) for x in camera[key]), f"s{i} invalid camera")
    wardrobe = facts["wardrobe"]
    texture = f'Some("{HEADS[i]}")' if HEADS[i] else "None"
    body = "pfbald01" if i in (2, 3, 4) else "pfbal01"
    require(wardrobe["loading"] == [] and wardrobe["wears"][0] ==
            f'pfbal pfhc01 {texture} Some("{body}") None', f"s{i} wrong PFHC01 appearance")
    dialogue = facts.get("dialogue")
    if scene == "dark":
        require(dialogue and dialogue["dialog"] == "end_trask01" and dialogue["entry"] == 55
                and dialogue["said"], f"s{i} wrong Trask line")
    else:
        require(dialogue is None and facts["ui"]["hud_hidden"] is False
                and facts["ui"]["screens"] == [] and facts["hud"]["icons"] > 0
                and facts["ui_drawn"]["camera"] is True and facts["ui_drawn"]["size"] == list(SIZE),
                f"s{i} expected the Taris HUD")
    return sim["hash"], camera, facts["render_adapter"], dialogue and dialogue["said"]


def read(folder, scene, mode, profile):
    manifest = json.loads((folder / "manifest.json").read_bytes())
    require(manifest["headless"] is True and manifest["script"] == commands(scene),
            "Capture recipe differs from the alignment test")
    require(PureWindowsPath(manifest["mods"]["file"]).name == profile + ".toml",
            "Expected the " + profile + " capture")
    states, portraits = [], []
    for i in range(len(HEADS)):
        facts = json.loads((folder / f"s{i}.json").read_bytes())["facts"]
        states.append(sample(facts, scene, mode, i))
        name = "repeat" if i == len(LEVELS) else f"face{i}"
        with Image.open(folder / (name + ".png")) as image:
            require(image.format == "PNG" and image.size == SIZE and image.mode in ("RGB", "RGBA"),
                    f"s{i} expected a 1280 by 720 RGB capture")
            image.load()
            if scene == "hud":
                portraits.append(image.crop(PORTRAIT).convert("RGB"))
    if portraits:
        require(portraits[0].tobytes() == portraits[-1].tobytes(),
                "Neutral HUD portrait did not return in " + profile)
    return manifest["git"], states, portraits


def changed(a, b):
    """Count each pixel once when any absolute RGB channel difference exceeds 8."""
    red, green, blue = ImageChops.difference(a, b).split()
    peak = ImageChops.lighter(ImageChops.lighter(red, green), blue)
    return sum(peak.histogram()[9:])


def check(scene, mode, base, effix):
    revision, before, original = read(base, scene, mode, "base")
    other, after, imported = read(effix, scene, mode, "effix")
    require(isinstance(revision, str) and revision.strip() and revision == other,
            "Missing or mismatched engine revision")
    for i, (a, b) in enumerate(zip(before, after)):
        require(a == b, f"s{i} mismatched simulation, camera, adapter or dialogue")
    result = {"scene": scene, "mode": mode, "matched_ticks": len(before),
              "stages": ["neutral", *LEVELS], "wardrobe_returned": True}
    if scene == "hud":
        counts = [changed(a, b) for a, b in zip(original, imported)]
        require(all(counts), "No HUD difference at one or more stages")
        for portraits in (original, imported):
            require(all(changed(a, b) for a, b in zip(portraits, portraits[1:])),
                    "Unchanged HUD portrait at an alignment transition")
        result.update(portrait_pixels=math.prod(original[0].size), changed_rgb_gt8=counts,
                      neutral_rgb_restored=True)
    return result


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    cli.add_argument("scene", choices=SCENES)
    cli.add_argument("mode", choices=MODES)
    cli.add_argument("base", type=Path)
    cli.add_argument("effix", type=Path)
    args = cli.parse_args()
    try:
        print(json.dumps(check(args.scene, args.mode, args.base, args.effix)))
    except Mismatch as error:
        cli.error(str(error))
    except (OSError, KeyError, TypeError, IndexError, ValueError, Image.DecompressionBombError):
        cli.error("Missing or invalid KJK manifest, dump or screenshot")
