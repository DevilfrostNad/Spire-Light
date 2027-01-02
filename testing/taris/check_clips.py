"""Compare live Classic poses at fixed simulation ticks in two KJK players."""
import argparse
import json
from pathlib import Path


EQUIP = ("ui open equip; wait 20f; ui click 890 272; wait 12f; ui click 381 210; wait 15f; "
         "ui click 391 636; wait 32f; ui close; ")
COMMANDS = {
    "mask": ("wait world; tick 375; wait 5s; dump a; screenshot face0; " + EQUIP +
             "tick 625; wait 75f; dump b; screenshot face1; " + EQUIP +
             "tick 875; wait 75f; dump c; screenshot face2; quit"),
    "pair": ("wait world; tick 400; wait 4s; arena god; arena spawn g_darkjedi01; wait 10f; "
             "tick 600; wait 8f; dump a; tick 650; wait 8f; dump b; tick 700; wait 8f; dump c; quit"),
    "switch": ("wait world; tick 375; wait 4s; dump a; ui keys tap F7; tick 625; wait 20f; dump b; "
               "ui keys tap F7; tick 875; wait 20f; dump c; quit"),
}


def require(ok, why):
    if not ok:
        raise ValueError(why)


def pose(case, index, facts):
    sim, rt, pipes = (facts[k] for k in ("sim", "rtwp", "pipelines"))
    pair = case == "pair"
    tick = ((600, 650, 700) if pair else (375, 625, 875))[index]
    require(sim["tick"] == tick and sim["source"] == "live" and not sim["script_faults"]
            and not sim["cap_hits"] and len(bytes.fromhex(sim["hash"])) == 32
            and sim["module"] == ("tat_m17aa" if pair else "tar_m02ac"), "wrong simulation")
    require(pipes["total"] > 0 and pipes["failed"] == pipes["waiting"] == 0
            and not facts["ui"]["refusals"] and not facts["ui"]["screens"], "incomplete frame")
    ja = case == "switch" and index == 1
    anim = rt["anim"]
    require(rt["mode"] == (None if ja else "kjk.kotor.classic_rtwp")
            and rt["me"]["rig"] == ("JaHybrid" if ja else "OdysseyNative")
            and rt["me"]["hp"] > 0 and anim["fading"] is False and anim["drawn"], "wrong pose")
    players = [c for c in facts["characters"]["roster"] if c["id"] == 0]
    masked = case == "mask" and index == 1
    require(len(players) == 1 and players[0]["disguised"] is masked, "wrong actor")
    if case == "mask":
        masks = facts["made"]["disguises"]
        require(facts["loot"]["worn"] == ([[1, "ptar_sitharmor"]] if masked else [])
                and len(masks) == int(masked), "disguise did not change")
        if masked:
            m = masks[0]
            require(m["id"] == 0 and m["appearance"] == 28 and m["drawn"]
                    and not m["loading"] and m["armour"] == "ptar_sitharmor", "armour not ready")
    if pair and index < 2:
        require(anim["own"]["exchange_id"] is not None
                and anim["own"]["exchange_id"] == anim["target"]["exchange_id"]
                and len(anim["drawn"]) >= 2, "missing paired attack")
    return dict(tick=tick, state=sim["hash"], hp=rt["me"]["hp"], clip=players[0]["clip"],
                own=anim["own"], drawn=anim["drawn"], disguised=masked)


def capture(case, folder):
    def read(name):
        return json.loads((folder / (name + ".json")).read_bytes())
    meta = read("manifest")
    require(meta["headless"] and meta["render_adapter"] and meta["script"] == COMMANDS[case],
            "wrong replay script or missing renderer")
    return [pose(case, i, read(name)["facts"]) for i, name in enumerate("abc")]


def compare(case, before, after):
    require(not before.samefile(after), "use two separate captures")
    for a, b in zip(capture(case, before), capture(case, after), strict=True):
        changed = [key for key in a if a[key] != b[key]]
        require(not changed, f"tick {a['tick']} changed {', '.join(changed)}")


def main():
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    parser.add_argument("case", choices=COMMANDS)
    parser.add_argument("--script", action="store_true")
    parser.add_argument("folders", nargs="*", type=Path)
    args = parser.parse_args()
    if args.script and not args.folders:
        print(COMMANDS[args.case])
        return
    if args.script or len(args.folders) != 2:
        parser.error("use --script or two log folders")
    try:
        compare(args.case, *args.folders)
    except (OSError, ValueError, TypeError, IndexError, KeyError) as error:
        parser.error(str(error))
    print(args.case, "matched at three ticks")


if __name__ == "__main__":
    main()
