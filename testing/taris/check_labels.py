"""Measure English K1 equipment labels on the Upper City loadout fixture."""
import argparse
from itertools import groupby
import json
from pathlib import Path

from check_equipment import RULES, require, validate

SIZES = ((960, 540), (1280, 720), (1920, 1080), (1024, 768), (1280, 800), (1680, 720))
SCRIPT = ("wait world; wait 2s; dump ready; ui open equip; wait 25f; dump opened; "
          "screenshot opened; ui close; wait 1s; dump end; quit")
BOXES = ((855, 387, 933, 447), (855, 460, 933, 520), (1004, 244, 1074, 274))


def spans(coords):
    """Split occupied rows or columns into contiguous groups."""
    for _, run in groupby(enumerate(sorted(set(coords))), lambda t: t[1] - t[0]):
        yield [coord for _, coord in run]


def lines(pixels, width):
    """Return each text band's width, height and count of horizontal runs."""
    blue = [(i % width, i // width) for i, (r, g, b) in enumerate(pixels)
            if r < 32 and g > 88 and b > 130]
    result = []
    for rows in spans(y for x, y in blue):
        xs = [x for x, y in blue if rows[0] <= y <= rows[-1]]
        result.append((max(xs) - min(xs) + 1, len(rows), len(list(spans(xs)))))
    return result


def assess(first, second, defense):
    """Flag layouts that no longer resemble Config 1, Config 2 and DEF.

    This measures shapes, not spelling. Check the original frames as well.
    """
    issues = []
    if len(defense) != 1 or defense[0][2] != 3 or defense[0][1] < 5:
        issues.append("DEF")
    if len(first) != len(second) or len(first) not in (1, 2):
        issues.append("layout")
    elif len(first) == 1:
        # On a single line the '2' extends farther than the '1'.
        if first[0][2] < 4 or second[0][2] < 4 or second[0][0] <= first[0][0]:
            issues.append("numbers")
    else:
        # Wrapped numbers should be alone on their second lines. A dangling
        # letter enlarges the band, even if it touches the number.
        w1, h1, n1 = first[1]
        w2, h2, n2 = second[1]
        if n1 != 1 or n2 != 1 or w1 >= h1 or w2 > 1.5 * h2:
            issues.append("split")
        if w2 <= w1 or min(h1, h2) < 5:
            issues.append("numbers")
    return issues


def boxes(size):
    """The equipment panel follows the menu width, its slots follow the height."""
    require(size in SIZES, "unsupported equipment layout")
    w, h = size
    scale = h / 720
    # KJK's default 16x9 menu caps the width and centres the layout.
    menu = min(w, 1280 * scale)
    centre = (menu * 894) / 1280 + (w - menu) / 2
    for left, top, right, bottom in BOXES:
        yield (round(centre + (left - 894) * scale), round(top * scale),
               round(centre + (right - 894) * scale), round(bottom * scale))


def measure(path, size):
    from PIL import Image
    bands = []
    with Image.open(path) as image:
        require(image.format == "PNG" and image.size == size and size in SIZES, "unexpected image")
        for box in boxes(size):
            area = image.crop(box).convert("RGB")
            pixels = area.get_flattened_data() if hasattr(area, "get_flattened_data") else area.getdata()
            bands.append(lines(pixels, area.width))
    return bands


def check(run, mode):
    meta = json.loads((run / "manifest.json").read_bytes())
    require(meta["headless"] and meta["script"] == SCRIPT and meta["render_adapter"],
            "unexpected script or renderer")
    size, tick = None, -1
    for name in ("ready", "opened", "end"):
        data = json.loads((run / (name + ".json")).read_bytes())["facts"]
        if size is None:
            size = tuple(data["ui"]["window"])
            require(size in SIZES, "unsupported window")
        focus = "BTN_INV_BODY" if name == "opened" else None
        now = validate(data, mode, 0, focus, size)
        require(now >= tick, "time went backwards")
        tick = now
    bands = measure(run / "opened.png", size)
    return {"size": size, "bands": bands, "issues": assess(*bands)}


def main():
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    parser.add_argument("run", nargs="?", type=Path)
    parser.add_argument("--mode", choices=RULES, default="classic")
    parser.add_argument("--script", action="store_true")
    args = parser.parse_args()
    if args.script:
        print(SCRIPT)
        return
    if not args.run:
        parser.error("Provide the KJK run folder")
    try:
        report = check(args.run, args.mode)
    except (OSError, ValueError, TypeError, KeyError) as exc:
        parser.error(str(exc))
    print(json.dumps(report))
    if report["issues"]:
        raise SystemExit(1)


if __name__ == "__main__":
    main()
