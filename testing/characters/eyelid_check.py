"""Print a KJK capture script or compare local PFHC01 runs on Taris or the Endar Spire."""
import argparse
import json
from pathlib import Path
import re

CAMERA = {"classic": "188.055038 79.623955 1.55 90 0 31",
          "ja": "188.935038 80.303955 1.57 180 0 32"}
MODES = {"classic": ("kjk.kotor.classic_rtwp", "GroundNav", "OdysseyNative"),
         "ja": (None, "JaDefault", "JaHybrid")}
TICKS = (140, 280, 298, 303, *range(305, 316), 317, 320, 324, 330)
DIALOG_TICKS = (4424, 4429, 4431, 4433, 4435, 4437, 4439, 4441, 4443, 4446, 4456)
CONTROL_TICKS = (4424, 4435, 4441, 4456)
DIALOG_WINDOWS = {"classic": ((586, 335, 630, 358), (645, 335, 687, 358), (590, 370, 684, 436)),
                  "ja": ((608, 335, 628, 358), (645, 335, 687, 358), (614, 370, 677, 424))}
# Image coordinates, not anatomical left/right. Windows include the motion
# of the head across the blink. Counts are not an estimate of eyelid area.
WINDOWS = {"classic": ((350, 176, 435, 264), (455, 176, 540, 264), (370, 284, 514, 390)),
           "ja": ((414, 248, 482, 323), (496, 248, 564, 323), (431, 337, 557, 405))}
TRACE = re.compile(r"\bSpire Light eyelids pfhc01 clip=pause1 node=(eyellid|eyerlid) "
                   r"changed=(\d+)/(\d+)\b", re.I)


def require(ok, msg):
    if not ok:
        raise ValueError(msg)


def commands(mode, dialogue=False, control=False):
    require(not control or dialogue, "--control requires --dialogue")
    if dialogue:
        # Re-equip the stock head before the reply to align pause1 across runs.
        cmd = ("wait world; tick 4110; wait 6s; wait 100f; dump start; alignment 40; "
               "tick 4125; wait 85f; dump dark; alignment 50; tick 4126; wait 85f; dump reset; ")
        for t in range(4151, DIALOG_TICKS[0], 25):
            cmd += f"tick {t}; wait 2f; "
        for t in (CONTROL_TICKS if control else DIALOG_TICKS):
            cmd += f"tick {t}; wait 9f; dump d{t}; screenshot b{t}; "
            if control:
                cmd += f"wait 15f; screenshot r{t}; "
        return cmd + ("quit" if control else "wait 15f; screenshot repeat; quit")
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


def check_reset(states):
    neutral = 'pfbal pfhc01 None Some("pfbal01") None'
    dark = 'pfbal pfhc01 Some("pfhc01d1") Some("pfbal01") None'
    for i, (f, tick, model) in enumerate(zip(states, [4110, 4125, 4126], [neutral, dark, neutral], strict=True)):
        w = f["wardrobe"]
        require(f["sim"]["tick"] == tick and f["sim"]["module"] == "end_m01aa"
                and w["dressings"] == i and not w["loading"] and w["wears"][0] == model,
                "Failed to reset the neutral head before dialogue")


def sample(f, mode, tick, dialogue=False):
    sim, rt, pipe = f["sim"], f["rtwp"], f["pipelines"]
    require(sim["tick"] == tick and sim["module"] == ("end_m01aa" if dialogue else "tar_m02ac")
            and re.fullmatch("[a-f0-9]{64}", sim["hash"]), "Wrong scene or tick")
    require(not sim["script_faults"] and not sim["cap_hits"] and not f["ui"]["refusals"],
            "Simulation or UI failure")
    require(pipe["total"] > 0 and not pipe["failed"] and not pipe["waiting"], "Unready shaders")
    require((rt["mode"], rt["me"]["locomotion"], rt["me"]["rig"]) == MODES[mode], "Combat mode")
    require(not f["wardrobe"]["loading"] and f["wardrobe"]["wears"][0] ==
            'pfbal pfhc01 None Some("pfbal01") None', "Not the neutral PFHC01 appearance")
    if dialogue:
        convo = f["dialogue"]
        require(convo["dialog"] == "end_trask01" and convo["entry"] == 55 and convo["answering"]
                and f["wardrobe"]["dressings"] == 2, "Wrong dialogue or changed appearance")
    actor = f["characters"]["roster"][0]
    require(actor["id"] == 0 and actor["head_yaw"] == actor["head_pitch"] == 0
            and actor["clip"]["gait"] == {"pause1": 1.0} and not actor["clip"]["acted"],
            "Unexpected idle pose")
    return (sim["hash"], f["camera_frame"], f["lighting"]["active"], f["render_adapter"])


def compare(mode, off, on, dialogue=False, *, off2=None):
    from PIL import Image, ImageChops

    def read(folder, name):
        with Image.open(folder / (name + ".png")) as im:
            require(im.format == "PNG" and im.size == (1280, 720) and im.mode in ("RGB", "RGBA"),
                    "Expected a 720p RGB screenshot")
            return im.convert("RGB")

    def counts(a, b):
        r, g, blue = ImageChops.difference(a, b).split()
        peak = ImageChops.lighter(ImageChops.lighter(r, g), blue)
        return [sum(peak.crop(box).histogram()[9:]) for box in (DIALOG_WINDOWS[mode] if dialogue else WINDOWS[mode])]

    control = off2 is not None
    script = commands(mode, dialogue, control)
    folders = (off, off2, on) if control else (off, on)
    require(len({p.resolve() for p in folders}) == len(folders), "Supply distinct log folders")
    configs = []
    for folder in folders:
        m = json.loads((folder / "manifest.json").read_bytes())
        require(m["script"] == script and m["headless"] and m["git"], "Capture recipe mismatch")
        if dialogue:
            check_reset(json.loads((folder / f"{n}.json").read_bytes())["facts"]
                        for n in ("start", "dark", "reset"))
        configs.append((m["git"], m["mods"], m["render_adapter"]))
        evidence((folder / "kjk.log").read_text(encoding="utf-8-sig"), folder == on)
    require(all(config == configs[0] for config in configs[1:]), "Different capture settings")
    results = {}
    ticks = CONTROL_TICKS if control else (DIALOG_TICKS if dialogue else TICKS)
    for tick in ticks:
        states = [sample(json.loads((p / f"d{tick}.json").read_bytes())["facts"], mode, tick, dialogue)
                  for p in folders]
        require(all(state == states[0] for state in states[1:]), f"Mismatched scene at {tick}")
        frames = [read(p, f"b{tick}") for p in folders]
        if control:
            a, b, c = frames
            results[tick] = {"off1_off2": counts(a, b), "off1_on": counts(a, c), "off2_on": counts(b, c),
                             "repeat_off1": counts(a, read(off, f"r{tick}")),
                             "repeat_off2": counts(b, read(off2, f"r{tick}")),
                             "repeat_on": counts(c, read(on, f"r{tick}"))}
        else:
            results[tick] = counts(*frames)
    report = {"mode": mode, "windows": ["left", "right", "lower_face"], "rgb_delta_gt8": results}
    if not control:
        report["repeat_off_on"] = [counts(frame, read(p, "repeat")) for frame, p in zip(frames, folders)]
    return report


def main(argv=None):
    cli = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    cli.add_argument("--dialogue", action="store_true", help="Check entry 55 on the Endar Spire")
    cli.add_argument("--control", action="store_true", help="Compare dialogue runs OFF1 OFF2 ON with per-tick repeats")
    cli.add_argument("mode", choices=CAMERA)
    cli.add_argument("captures", nargs="*", type=Path)
    args = cli.parse_args(argv)
    if args.control and not args.dialogue:
        cli.error("--control requires --dialogue")
    if not args.captures:
        print(commands(args.mode, args.dialogue, args.control))
    elif args.control:
        if len(args.captures) != 3:
            cli.error("Supply three log folders in OFF1 OFF2 ON order.")
        off1, off2, on = args.captures
        print(json.dumps(compare(args.mode, off1, on, dialogue=True, off2=off2)))
    elif len(args.captures) == 2:
        print(json.dumps(compare(args.mode, *args.captures, dialogue=args.dialogue)))
    else:
        cli.error("Supply both log folders in off, on order.")


if __name__ == "__main__":
    main()
