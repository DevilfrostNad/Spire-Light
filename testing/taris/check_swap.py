"""Check both the K1 swap button and its effect on the equipped weapon."""
import argparse
import json
from pathlib import Path

from check_equipment import ITEMS, RULES, SIZE, require, validate

BUTTON = "BTN_SWAPWEAPONS"
SCRIPT = (
    "wait world; wait 2500ms; dump ready; ui open equip; wait 20f; "
    "ui pointer 890 272; wait 8f; ui click 381 210; wait 15f; ui click 391 636; wait 30f; "
    "ui pointer 968 418; wait 8f; ui click 381 210; wait 15f; ui click 391 636; wait 30f; "
    "ui pointer 968 493; wait 8f; ui click 381 210; wait 15f; ui click 391 636; wait 35f; "
    "dump before; screenshot before; ui pointer 897 547; wait 8f; dump hover; screenshot hover; "
    "ui click 897 547; wait 45f; dump after; screenshot after; ui close; wait 1400ms; dump closed; "
    "ui open equip; wait 20f; dump reopen; screenshot reopen; ui click 897 547; wait 45f; "
    "dump reset; screenshot reset; ui close; wait 1400ms; dump end; quit"
)


def yellow(path):
    """Count highlighted text inside the button, excluding its border."""
    from PIL import Image
    with Image.open(path) as image:
        require(image.format == "PNG" and image.size == SIZE, "incorrect screenshot")
        area = image.crop((663, 535, 1128, 562)).convert("RGB")
        pixels = area.get_flattened_data() if hasattr(area, "get_flattened_data") else area.getdata()
        return sum(r > 155 and g > 140 and b < 100 for r, g, b in pixels)


CYCLE_SCRIPT = SCRIPT.removesuffix("quit") + (
    "ui keys tap F7; wait 1500ms; dump switched; ui open equip; wait 25f; "
    "ui pointer 897 547; wait 10f; dump disabled; screenshot disabled; ui click 897 547; wait 45f; "
    "dump blocked; screenshot blocked; ui close; wait 1s; ui keys tap F7; wait 1500ms; dump returned; "
    "ui open equip; wait 25f; ui pointer 897 547; wait 10f; dump enabled; screenshot enabled; "
    "ui click 897 547; wait 45f; dump swapped; screenshot swapped; ui close; wait 1s; dump finish; quit"
)


HOLD_SCRIPT = (
    "wait world; wait 2500ms; await /pipelines/waiting == 0 15s; dump ready; "
    "ui keys hold F7; wait 500ms; dump first; wait 1500ms; dump held; ui keys up F7; wait 500ms; dump released; "
    "ui open options_combat; wait 30f; dump opened; ui keys hold F7; wait 1s; dump blocked; "
    "ui close; wait 1s; dump crossed; ui keys up F7; wait 500ms; dump closed; "
    "ui keys hold F7; wait 500ms; dump second; wait 1500ms; dump returned; ui keys up F7; wait 500ms; dump end; quit"
)


def check_hold(run, mode):
    meta = json.loads((run / "manifest.json").read_bytes())
    require(meta["headless"] is True and meta["script"] == HOLD_SCRIPT and meta["render_adapter"],
            "different input script or missing renderer")
    other = "ja" if mode == "classic" else "classic"
    movement = {"classic": ("GroundNav", "OdysseyNative"), "ja": ("JaDefault", "JaHybrid")}
    frame = tick = -1
    for name in ("ready", "first", "held", "released", "opened", "blocked", "crossed", "closed",
                 "second", "returned", "end"):
        shot = json.loads((run / (name + ".json")).read_bytes())
        facts = shot["facts"]
        sim, rt, pipes = (facts[k] for k in ("sim", "rtwp", "pipelines"))
        require(shot["frame"] > frame and sim["tick"] > tick and sim["source"] == "live"
                and sim["module"] == "tar_m02ac" and sim["script_faults"] == [] and sim["cap_hits"] == 0,
                f"{name}: inconsistent world state")
        frame, tick = shot["frame"], sim["tick"]
        require(pipes["total"] > 0 and pipes["failed"] == pipes["waiting"] == 0,
                f"{name}: renderer not ready")
        expected = ["options_combat"] if name in ("opened", "blocked") else []
        require(facts["ui"]["screens"] == expected, f"{name}: unexpected menu state")
        active = mode if name in ("ready", "second", "returned", "end") else other
        me = rt["me"]
        require(facts["duel"]["rules"] == RULES[mode][0] and rt["mode"] == RULES[active][1]
                and (me["locomotion"], me["rig"]) == movement[active] and me["hp"] > 0,
                f"{name}: incorrect combat mode or character state")
    # Two snapshots can miss an even number of extra toggles. Check the
    # whole log, including initial activation when starting in Classic.
    key = "the combat modes in use changed "
    log = (run / "kjk.log").read_text(encoding="utf-8-sig")
    events = [line.partition(key)[2] for line in log.splitlines() if key in line]
    start = 'modes=["kjk.kotor.classic_rtwp"]'
    expected = [start, "modes=[]"]
    if mode == "classic":
        expected.append(start)
    require(events == expected, "missing or extra combat mode change")
    return {"start": mode, "during": other, "finish": mode, "switches": 2}


def check(run, mode, cycle=False):
    require(not cycle or mode == "ja", "start the F7 test in JA")
    meta = json.loads((run / "manifest.json").read_bytes())
    require(meta["headless"] and meta["script"] == (CYCLE_SCRIPT if cycle else SCRIPT) and meta["render_adapter"],
            "different input script or missing renderer")
    tick = -1
    counts = {}
    names = ("ready", "before", "hover", "after", "closed", "reopen", "reset", "end")
    if cycle:
        names += ("switched", "disabled", "blocked", "returned", "enabled", "swapped", "finish")
    for name in names:
        active = "classic" if name in ("switched", "disabled", "blocked") else mode
        facts = json.loads((run / (name + ".json")).read_bytes())["facts"]
        swapped = active == "ja" and name in ("after", "closed", "reopen", "swapped", "finish")
        contact = name in ("hover", "after", "reset", "disabled", "blocked", "enabled", "swapped")
        focus = {"before": "BTN_EQUIP", "reopen": "BTN_INV_BODY"}.get(name)
        try:
            if contact:
                focus = facts["ui"]["focused"]
                require(focus and (focus == BUTTON) == (active == "ja"), "unexpected swap focus")
            now = validate(facts, active, 0 if name == "ready" else 3, focus, swapped=swapped,
                           ja_session=cycle)
            require(now >= tick, "time went backwards")
            tick = now
            if name != "ready":
                primary, secondary = facts["armory"]["holds"]["Seat(0)"]
                expected = ITEMS[2 if swapped else 1][1]
                require(primary and primary[1] == expected and secondary is None and
                        not facts["armory"]["loading"], "incorrect visible weapon")
            if focus:
                counts[name] = yellow(run / (name + ".png"))
                if contact and active == "ja":
                    require(counts[name] >= 150, "missing swap highlight")
                else:
                    require(counts[name] < 20, "unexpected swap highlight")
        except ValueError as exc:
            raise ValueError(f"{name}: {exc}") from exc
    return counts


def main():
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    parser.add_argument("--script", action="store_true")
    action = parser.add_mutually_exclusive_group()
    action.add_argument("--hold", action="store_true", help="hold F7 in play and across menu close")
    action.add_argument("--cycle", action="store_true", help="switch JA to Classic and back with F7")
    parser.add_argument("--mode", choices=RULES)
    parser.add_argument("run", nargs="?", type=Path)
    args = parser.parse_args()
    if args.script:
        print(HOLD_SCRIPT if args.hold else CYCLE_SCRIPT if args.cycle else SCRIPT)
        return
    if not args.run or not args.mode:
        parser.error("provide a run directory and --mode, or use --script")
    try:
        print(check_hold(args.run, args.mode) if args.hold else check(args.run, args.mode, args.cycle))
    except (ValueError, KeyError, TypeError, IndexError, OSError) as exc:
        parser.error(str(exc))


if __name__ == "__main__":
    main()
