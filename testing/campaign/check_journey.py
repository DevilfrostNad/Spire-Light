"""Check K1 story transitions in paired isolated Classic and JA game runs."""
import argparse
import json
import math
import re
import struct
from pathlib import Path

from check_loads import MODES, local, png, state
from run_chain import require

LEVIATHAN = ("wait world; dump loaded; await /sim/module == lev_m40aa 120s; wait world; "
             "await /dialogue/dialog == lev40_sithcomman 90s; dump arrival; "
             "await /dialogue/answering == true 180s; dump settled; screenshot choice; quit")
FORGE = ("wait world; dump loaded; wait 4s; dump ramp; wait {seconds}s; dump party; "
         "screenshot choice; ui press BTN_DONE; wait 12s; dump settled; screenshot landed; quit")
ROUTES = {
    "leviathan": ("k1-14", "ebo_m40aa", "lev_m40aa", "lev40_wptorturecs"),
    "forge": ("k1-18", "ebo_m12aa", "sta_m45aa", "k_sta_ebon_hawk_transition"),
}


def forge_moves(replay, mode):
    """Read only movement up to the party screen from a local KJKR 72 run."""
    require(replay[:25] == struct.pack("<4sIII", b"KJKR", 72, 125, 9) + b"ebo_m12aa",
            "Expected the K1-18 recording at 125 Hz.")
    marker = bytes.fromhex("000c01ffff0800010000")
    count = 1154
    start = replay.find(marker) - count * 32
    require(start > 25 and replay.count(marker) == 1, "Unknown party checkpoint.")

    def degrees(angle):
        # KJK truncates on conversion to 16-bit angles. Aim inside each bin.
        return f"{(angle + math.copysign(.5, angle)) * 360 / 65536:.3f}"

    seq = ["11421272ms"]  # K1-18 starts at tick 1427659. Moves use absolute time.
    previous = None
    for i in range(count):
        pos = start + i * 32
        frame = replay[pos:pos + 32]
        require(frame[:5] == bytes.fromhex("0800010000") and frame[9:12] == b"\0\0\x7f"
                and frame[12:] == bytes(16) + struct.pack("<I", int(i == count-1)),
                "Expected forward movement without any actions.")
        pitch, yaw = struct.unpack_from("<hh", frame, 5)
        part = "8ms w yaw " + degrees(yaw)
        if pitch != previous:
            part += " pitch " + degrees(pitch)
        seq.append(part)
        previous = pitch
    if mode == "classic":
        # Classic stops at the corner below the hatch. Back up, turn and walk in.
        seq.extend(["320ms w yaw -30.24", "680ms w yaw 59.76", "2160ms w yaw 149.76"])
    return ";".join(seq)


def commands(route, mode):
    if route == "leviathan":
        return LEVIATHAN
    return FORGE.format(seconds=10 if mode == "classic" else 8)


def verify(route, mode, frames):
    _, origin, target, waypoint = ROUTES[route]
    first = frames["loaded"]["lifecycle"]["first"]
    require(first["module"] == origin and re.fullmatch(r"[a-f0-9]{64}", first["hash"]),
            "Unexpected slot origin.")
    previous = -1
    tags = ("loaded", "arrival", "settled") if route == "leviathan" else (
        "loaded", "ramp", "party", "settled")
    for tag in tags:
        f = frames[tag]
        sim, life = f["sim"], f["lifecycle"]
        arrived = tag in ("arrival", "settled")
        module = target if arrived else origin
        require(life["first"] == first and not life["declined"] and life["installing"] is None
                and life["loading_screen"] is False and "loading" not in f["ui"]["screens"]
                and sim["module"] == module and sim["tick"] > previous
                and sim["script_faults"] == [] and f["pipelines"]["failed"] == 0
                and f["movies"]["play"] is True and f["cheats"]["used"] is False,
                f"Invalid story step {tag}.")
        previous = sim["tick"]
        require([(v["module"], v["arrival"]) for v in life["installs"]] ==
                ([(target, waypoint)] if arrived else []), "Unexpected module transition.")
        refusals = f["ui"]["refusals"]
        require(refusals == [] or (tag == "party" and refusals == ["texture po_no"]),
                "Review UI refusals.")
        # The very first frame may still report the rig stored in the save.
        # Both the approach and the destination must use the requested mode.
        if tag != "loaded":
            state(f, module, mode, pending=None if tag == "settled" else [])
    end = frames["settled"]
    dialogue = end["dialogue"]
    if route == "leviathan":
        opening = frames["arrival"]["dialogue"]
        require(opening["dialog"] == "lev40_sithcomman" and not opening["answering"]
                and dialogue["dialog"] == "lev40_saul403" and dialogue["entry"] == 10
                and dialogue["answering"] is True, "Missing first choice on Leviathan.")
    else:
        require(frames["party"]["ui"]["screens"] == ["party"] and
                "party" not in end["ui"]["screens"] and dialogue["dialog"] == "k_sta_jedifem"
                and dialogue["entry"] == 4,
                "Party selection or arrival conversation missing.")
    return {"tick": previous, "dialog": dialogue["dialog"], "entry": dialogue["entry"],
            "dropped_ms": end["sim"]["dropped_ms"],
            "party_warnings": frames.get("party", {}).get("ui", {}).get("refusals", [])}


def check(root, saves, route, mode):
    slot = ROUTES[route][0]
    for name in ("save.kjkv", "meta.json"):
        key = slot + "/" + name
        require(local(saves, key) == local(root, "saves/" + key), "Slot changed.")
    logs, = (root / "home/logs").iterdir()
    require(logs.resolve(strict=True) == logs and logs.is_dir(), "Use a single local game log.")
    manifest = json.loads(local(logs, "manifest.json"))
    require(manifest["headless"] is True and manifest["script"] == commands(route, mode),
            "Wrong command sequence.")
    log = local(root, "console.txt").decode("utf-8-sig")
    require("The profile has 2 mods." in log and "console: done: quit" in log and
            not re.search(r" ERROR |WARN console:|runs on stand-ins|left out|starts without", log),
            "Review game log.")
    listeners = re.findall(r"^listening on (\S+)", log, re.M)
    if route == "forge":
        require(len(listeners) == 1 and re.fullmatch(r"127\.0\.0\.1:\d+", listeners[0])
                and "1 seats; guests play" in log and log.count("net: Joined") == 1
                and "net: Joined { peer: Local(" in log, "Expected one local host.")
        png(local(logs, "landed.png"))
    else:
        require(not listeners, "Use a solo session for the Leviathan.")
    png(local(logs, "choice.png"))
    frames = {tag: json.loads(local(logs, tag + ".json"))["facts"]
              for tag in re.findall(r"dump (\w+)", manifest["script"])}
    result = verify(route, mode, frames)
    fingerprint = frames["loaded"]["lifecycle"]["first"]["hash"]
    require(f"seats=1 hash={fingerprint} save=" in log, "Initial save mismatch.")
    return fingerprint, result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("route", choices=ROUTES)
    parser.add_argument("saves", type=Path, nargs="?")
    for mode in MODES:
        parser.add_argument(mode, type=Path, nargs="?")
    parser.add_argument("--commands", choices=MODES, help="print the KJK --cmds argument")
    parser.add_argument("--replay", type=Path, help="instead print the Forge --moves argument")
    args = parser.parse_args()
    if args.commands:
        if args.saves or args.classic or args.ja:
            parser.error("Use --commands separately from the paired check.")
        if args.replay:
            if args.route != "forge":
                parser.error("Use --replay only for the Forge.")
            path = args.replay.absolute()
            print(forge_moves(local(path.parent.resolve(strict=True), path.name), args.commands))
        else:
            print(commands(args.route, args.commands))
        return
    if args.replay or not all((args.saves, args.classic, args.ja)):
        parser.error("Provide the original QA saves, Classic run and JA run.")
    checks = {m: check(getattr(args, m).resolve(strict=True), args.saves.resolve(strict=True),
                       args.route, m) for m in MODES}
    require(len({v[0] for v in checks.values()}) == 1, "Different initial saves.")
    for mode, (_, result) in checks.items():
        print(mode, json.dumps(result, sort_keys=True))


if __name__ == "__main__":
    try:
        main()
    except (ValueError, KeyError, TypeError, OSError) as exc:
        raise SystemExit(f"Transition check failed: {exc}") from exc
