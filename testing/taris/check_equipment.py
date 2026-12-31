"""Exercise K1 equipment using pointer input in an isolated Upper City stage."""
import argparse
import json
from pathlib import Path

SIZE = (1280, 720)
RULES = {"classic": ("advanced", "kjk.kotor.classic_rtwp"), "ja": ("ja", None)}
ITEMS = ((1, "g_a_clothes01"), (4, "g_w_blstrrfl001"), (18, "g_w_vbroshort01"))
# The second row on the first hand is a blade. Cancel before choosing the rifle.
CASES = (
    ("body", "BODY", 890, 272, 210, "backbody", 0),
    ("wear", "BODY", 890, 272, 210, "okwear", 1),
    ("left", "WEAP_L", 818, 418, 210, "refused", 1),
    ("first", "WEAP_R", 968, 418, 268, "backfirst", 1),
    ("rifle", "WEAP_R", 968, 418, 210, "okrifle", 2),
    ("second", "WEAP_R2", 968, 493, 210, "oksecond", 3),
)


def script(route):
    if route not in ("slot", "row"):
        raise ValueError("Choose slot or row")
    point = "click" if route == "slot" else "pointer"
    parts = ["wait world", "wait 2200ms", "dump ready", "ui open equip", "wait 20f", "screenshot opened"]

    def capture(name, frames=15):
        parts.extend((f"wait {frames}f", "dump " + name, "screenshot " + name))

    for name, _, x, y, row, action, _ in CASES:
        parts.append(f"ui {point} {x} {y}")
        capture(name + "Start")
        parts.append(f"ui pointer 381 {row}")
        capture(name + "Hover", 6)
        parts.append(f"ui click 381 {row}")
        capture(name + "Card")
        parts.append("ui click 201 636" if action.startswith("back") else "ui click 391 636")
        capture(action, 15 if action == "refused" else 32)
    parts.extend(("ui close", "wait 1s", "dump end", "screenshot end", "quit"))
    return "; ".join(parts)


def require(ok, message):
    if not ok:
        raise ValueError(message)


def validate(facts, mode, count, focus, size=SIZE, *, swapped=False, ja_session=False):
    sim, ui, loot, p = (facts[k] for k in ("sim", "ui", "loot", "pipelines"))
    require(sim["module"] == "tar_m02ac" and not sim["script_faults"], "wrong area or a script fault")
    # F7 changes the active mode but the session keeps the original saber rules.
    rules = RULES["ja" if ja_session else mode][0]
    require((facts["duel"]["rules"], facts["rtwp"]["mode"]) == (rules, RULES[mode][1]), "combat mode changed")
    require(p["total"] > 0 and p["waiting"] == p["failed"] == 0, "graphics pipelines not ready")
    require(tuple(ui["window"]) == size and ui["scale_factor"] == 1, "incorrect window or UI scale")
    require(ui["screens"] == (["equip"] if focus else []) and ui["focused"] == focus, "unexpected menu focus")
    worn = [list(pair) for pair in ITEMS[:count]]
    if swapped:
        require(mode == "ja" and count == len(ITEMS), "unexpected weapon swap")
        worn[1][1], worn[2][1] = worn[2][1], worn[1][1]
    require(sorted(loot["worn"]) == worn and len(loot["members"]) == 1 and
            loot["members"][0]["id"] == 0 and sorted(loot["members"][0]["worn"]) == worn,
            "wrong equipment or wearer")
    require(sorted(loot["party"]) == sorted(tag for _, tag in ITEMS[count:]), "inventory changed")
    return sim["tick"]


def classify(pixels):
    # The upper right area changes from a grid of slots to a description.
    # Measure both the panel and its title so that an empty panel cannot pass.
    dark = ink = red = 0
    for r, g, b in pixels:
        dark += r < 8 and 13 < g < 33 and 23 < b < 48
        ink += r < 32 and g > 88 and b > 130
        red += r > 125 and g < 67 and b < 55
    if dark >= 18000:
        if red > 500:
            return "warning"
        if ink > 160:
            return "description"
    elif dark < 4000 and ink > 1000:
        return "slots"
    raise ValueError("unknown or empty panel")


def panel(file):
    from PIL import Image
    with Image.open(file) as image:
        require(image.format == "PNG" and image.size == SIZE, "incorrect screenshot")
        area = image.crop((665, 166, 1108, 226)).convert("RGB")
        return classify(area.get_flattened_data() if hasattr(area, "get_flattened_data") else area.getdata())


def check(run, route, mode):
    meta = json.loads((run / "manifest.json").read_bytes())
    require(meta["headless"] and meta["script"] == script(route) and meta["render_adapter"],
            "different input script or missing renderer")
    tick = -1

    def step(tag, n, focus=None, expect=None):
        nonlocal tick
        data = json.loads((run / (tag + ".json")).read_bytes())["facts"]
        try:
            now = validate(data, mode, n, focus)
            require(now >= tick, "time went backwards")
            tick = now
            if expect:
                observed = panel(run / (tag + ".png"))
                require(observed == expect, f"expected {expect}, saw {observed}")
        except ValueError as exc:
            raise ValueError(f"{tag}: {exc}") from exc
        return data

    step("ready", 0)
    require(panel(run / "opened.png") == "slots", "the equipment grid did not open")
    count = 0
    for name, button, _, _, _, action, result in CASES:
        card = "warning" if name == "left" else "description"
        before = card if route == "slot" else "slots"
        step(name + "Start", count, "BTN_INV_" + button, before)
        step(name + "Hover", count, "LB_ITEMS", before)
        selected = step(name + "Card", count, "LB_ITEMS", card)
        focus = "BTN_BACK" if action.startswith("back") else "BTN_EQUIP"
        after = step(action, result, focus, "slots")
        if action == "refused":
            require(after["loot"]["feedback"] and after["loot"]["feedback"] != selected["loot"]["feedback"],
                    "no new feedback for the refused blade")
        count = result
    final = step("end", 3)
    armory, wardrobe = final["armory"], final["wardrobe"]
    primary, secondary = armory["holds"]["Seat(0)"]
    require(primary and primary[1] == ITEMS[1][1] and secondary is None and
            not armory["loading"] and not wardrobe["loading"] and
            wardrobe["wears"][0].split()[:2] == ["pfbbl", "pfhc01"],
            "the player model did not change into clothing with a rifle")
    print(f"{mode}/{route}: 6 cards, 2 cancellations, 1 refusal, clothing, rifle and spare blade verified")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("route", choices=("row", "slot"))
    parser.add_argument("--mode", choices=RULES)
    parser.add_argument("--run", type=Path, help="directory containing the KJK manifest, dumps and screenshots")
    args = parser.parse_args()
    if args.run is None:
        print(script(args.route))
        return
    if not args.mode:
        parser.error("--mode is required with --run")
    try:
        check(args.run, args.route, args.mode)
    except (OSError, KeyError, TypeError, IndexError, ValueError) as exc:
        parser.exit(1, f"equipment check failed: {exc}\n")


if __name__ == "__main__":
    main()
