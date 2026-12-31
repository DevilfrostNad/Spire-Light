"""Compare original K1 portrait materials with head tracking disabled in both passes."""
import argparse
import json
from pathlib import Path
import re

from speech_check import MODES, SHOTS, number, read, require


# Region bounds for the fixed 1280x720 cameras. They include some background.
REGIONS = {
    "trask": ((460, 150, 710, 440), (540, 242, 691, 298), (485, 150, 684, 191)),
    "carth": ((480, 195, 720, 565), (510, 351, 694, 412), (490, 200, 699, 296)),
    "bastila": ((320, 150, 610, 530), (350, 300, 550, 370), (375, 185, 550, 258)),
}
HEADS = {"trask": "n_traskh", "carth": "p_carthh", "bastila": "p_bastilah"}


def pose(facts):
    who = facts["dialogue"]["mouth"]["speaker"]
    actor, = (c for c in facts["characters"]["roster"] if c["id"] == who)
    require(all(number(actor[k]) and actor[k] == 0 for k in ("head_yaw", "head_pitch")),
            "Automatic head turning detected. Set KJK_HEAD_LOOK=off for both captures.")
    require(number(actor["legs_yaw"]) and len(actor["soles_m"]) == 3 and all(map(number, actor["soles_m"])),
            "No speaker position.")
    return [actor[k] for k in ("legs", "torso", "legs_yaw", "soles_m", "view")]


def materials(log, character, enabled, masked=False):
    records = re.findall(r"Spire Light portrait ([a-z0-9_]+)/[^\r\n]*?material=([a-z]+)\b", log, re.I)
    layers = {kind.lower() for model, kind in records if model.lower() == HEADS[character]}
    if enabled:
        required, other = ("mask", "skin") if masked else ("skin", "mask")
        require({required, "eyes"} <= layers and other not in layers,
                "Head materials not confirmed for this character.")
    else:
        require(not records, "Baseline already uses portrait materials.")
    return sorted(layers)


def capture(folder, shot, mode, character, enabled, masked=False):
    docs, _ = read(folder, shot, mode, False)
    actors = [pose(json.loads((folder / f"s{i}.json").read_bytes())["facts"]) for i in range(5)]
    require(actors[3] == actors[4], "Speaker moved during the reference repeat.")
    layers = materials((folder / "kjk.log").read_text(encoding="utf-8", errors="replace"), character, enabled, masked)
    return (docs, actors), layers


def frames(folder):
    from PIL import Image
    out = []
    for name in ("face0", "face1", "face2", "face3", "repeat"):
        with Image.open(folder / f"{name}.png") as im:
            require(im.size == (1280, 720) and im.format == "PNG", "Unexpected capture size.")
            out.append(im.convert("RGB"))
    return out


def count(a, b, region, threshold=8):
    from PIL import ImageChops
    r, g, blue = ImageChops.difference(a.crop(region), b.crop(region)).split()
    return sum(ImageChops.lighter(ImageChops.lighter(r, g), blue).histogram()[threshold + 1:])


PAIRS = ("portraits", "mask", "masks")


def measure(character, mode, off, on, pair="portraits"):
    require(pair in PAIRS, "Unknown comparison.")
    shot = SHOTS[character]
    reference, base = capture(off, shot, mode, character, pair != "portraits", pair == "masks")
    active, layers = capture(on, shot, mode, character, True, pair != "portraits")
    require(reference == active, "Unmatched game state, speaker, orientation, line or adapter.")
    a, b = frames(off), frames(on)
    require(all(x.crop((0, 568, 1280, 720)).tobytes() == y.crop((0, 568, 1280, 720)).tobytes()
                for x, y in zip(a, b)), "Subtitle region changed.")
    stats = {"character": character, "materials": layers, "mode": mode}
    if pair != "portraits":
        stats.update(pair=pair, reference_materials=base)
    for key, rect in zip(("head", "eyes", "hairline"), REGIONS[character]):
        stats[key] = {"pairs": [count(x, y, rect) for x, y in zip(a[:4], b[:4])],
                      "repeats": [count(run[3], run[4], rect) for run in (a, b)]}
        if pair != "portraits":
            stats[key]["pairs_gt1"] = [count(x, y, rect, 1) for x, y in zip(a[:4], b[:4])]
            stats[key]["repeats_gt1"] = [count(run[3], run[4], rect, 1) for run in (a, b)]
    return stats


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    cli.add_argument("character", choices=SHOTS)
    cli.add_argument("--mode", choices=MODES, default="classic")
    cli.add_argument("--pair", choices=PAIRS, default="portraits",
                     help="Portraits off/on, skin/mask, or two masked runs. Check input encodings independently.")
    cli.add_argument("--off", "--reference", type=Path, required=True)
    cli.add_argument("--on", "--variant", type=Path, required=True)
    args = cli.parse_args()
    print(json.dumps(measure(args.character, args.mode, args.off, args.on, args.pair), indent=2))
