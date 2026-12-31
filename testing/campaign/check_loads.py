"""Verify isolated Classic and JA captures against K1 campaign test slots."""
import argparse
import hashlib
import json
from pathlib import Path
import re
import struct
import sys
import zlib

from run_chain import SLOTS, require

MODES = {"classic": ("kjk.kotor.classic_rtwp", "GroundNav", "OdysseyNative"),
         "ja": (None, "JaDefault", "JaHybrid")}
DETAIL = "people,armor,weapons,droids"
SCRIPT = "wait world; wait 2s; dump loaded; screenshot scene; wait 1500ms; dump settled; quit"
ISSUES = ("missing_models", "missing_textures", "missing_clips", "creature_refusals",
          "skin_vertices_weight_below_half")


def script(slot, tone=False):
    if tone:
        return SCRIPT.replace("wait 2s", "wait 2120ms")
    # The Leviathan slot starts aboard the Ebon Hawk. Its scripted transfer
    # begins immediately. Let it finish before recording the destination.
    return SCRIPT.replace("wait 2s", "wait 8s") if slot == "k1-14" else SCRIPT


def destination(facts, module, slot):
    life = facts["lifecycle"]
    require(life["first"]["module"] == module and life["loading_screen"] is False
            and life["installing"] is None and not life["declined"]
            and "loading" not in facts["ui"]["screens"], "Wrong origin or load in progress.")
    if slot == "k1-14":
        require(module == "ebo_m40aa" and any(step.get("module") == "lev_m40aa"
                and step.get("arrival") == "lev40_wptorturecs" for step in life["installs"]),
                "Missing Leviathan arrival.")
        return "lev_m40aa"
    return module


def local(root, name, limit=64 << 20):
    file = root / name
    require(not file.is_symlink() and file.resolve(strict=True).is_relative_to(root) and
            file.is_file() and 0 < file.stat().st_size <= limit, "Expected local file " + name)
    return file.read_bytes()


def png(data, size="1280x720"):
    require(size in ("1280x720", "1920x1080"), "Unsupported size.")
    wanted = tuple(map(int, size.split("x")))
    require(data.startswith(b"\x89PNG\r\n\x1a\n"), "Missing PNG signature.")
    pos, image = 8, False
    while pos + 12 <= len(data):
        size, tag = struct.unpack_from(">I4s", data, pos)
        end = pos + 8 + size
        require(end + 4 <= len(data) and zlib.crc32(data[pos+4:end]) ==
                struct.unpack_from(">I", data, end)[0], "Broken PNG chunk.")
        if pos == 8:
            require(tag == b"IHDR" and size == 13 and
                    struct.unpack_from(">II", data, pos+8) == wanted, "Unexpected frame dimensions.")
        if tag == b"IDAT" and size:
            image = True
        pos = end + 4
        if tag == b"IEND":
            require(image and size == 0 and pos == len(data), "Incomplete frame.")
            return
    raise ValueError("Missing PNG end.")


class WarmingUp(ValueError):
    """Only pipelines that are still compiling can qualify for a fresh attempt."""


def state(facts, module, mode, *, pending=None):
    combat, locomotion, rig = MODES[mode]
    rtwp, sim, scene = facts["rtwp"], facts["sim"], facts["scene"]
    me, pipelines = rtwp["me"], facts["pipelines"]
    require(sim["module"] == module and scene["name"].endswith(" in " + module)
            and scene["meshes"] > 0 and scene["materials"] > 0, "Wrong scene or empty scene.")
    require(type(sim["tick"]) is int and sim["tick"] > 0 and
            re.fullmatch("[a-f0-9]{64}", sim["hash"]), "Missing simulation data.")
    # KJK joins script faults and runaways here. cap_hits belongs to the
    # asynchronous step queue and does not indicate a script error.
    faults = sim.get("script_faults")
    require(isinstance(faults, list), "Missing script report.")
    require(not faults, f"Script failures at tick {sim['tick']}: {len(faults)}.")
    require(all(type(sim.get(k)) is int and sim[k] >= 0 for k in ("cap_hits", "dropped_ms")),
            "Missing or invalid simulation timing counters.")
    require((rtwp["mode"], me["locomotion"], me["rig"]) == (combat, locomotion, rig),
            "Wrong combat mode, locomotion or rig.")
    require(me["hp"] > 0 and rtwp["paused"] is False and facts["cheats"]["used"] is False,
            "Expected a living character in normal play.")
    require(pipelines["total"] > 0 and pipelines["failed"] == 0 and
            type(pipelines["waiting"]) is int and 0 <= pipelines["waiting"] <= pipelines["total"],
            "Rendering pipelines failed or have invalid counters.")
    if pending is None:
        require(pipelines["waiting"] == 0, "Rendering pipelines still pending.")
    else:
        pending.append(pipelines["waiting"])
    require(all(isinstance(scene[key], list) for key in ISSUES), "Incomplete geometry report.")
    return {key: len(scene[key]) for key in ISSUES}


def check(root, saves, slot, mode, size="1280x720", tone=False):
    require(slot in SLOTS and mode in MODES, "Unexpected load.")
    require(root.is_dir() and not root.is_symlink() and root.resolve() == root,
            "Use the isolated capture folder.")
    for name in (slot + "/save.kjkv", slot + "/meta.json"):
        require(local(saves, name) == local(root, "saves/" + name), "Test slot changed.")
    module = json.loads(local(saves, slot + "/meta.json"))["module"]
    require(re.fullmatch("[a-z0-9_]{1,16}", module), "Unexpected module.")
    run = json.loads(local(root, "run.json"))
    manifest = json.loads(local(root, "manifest.json"))
    args = run["args"]
    require(run["mode"] == mode and run["detail"] == DETAIL and run["portraits"] == "on"
            and args == ["--profile", manifest["mods"]["file"], "--load", slot, "--headless",
                         "--size", size, "--cmds", script(slot, tone)] and manifest["headless"] is True
            and manifest["script"] == script(slot, tone), "Wrong capture configuration.")
    evidence = local(root, "evidence.txt").decode("utf-8-sig")
    require(not re.search(r"ERROR|runs on stand-ins|left out|starts without", evidence), "Review engine log.")
    amounts = {key: len(re.findall("^Spire Light " + key + " ", evidence, re.M))
               for key in ("detail", "portrait")}
    require(amounts["detail"] > 0, "No evidence of active detail.")
    before, after = [json.loads(local(root, tag + ".json"))["facts"] for tag in ("loaded", "settled")]
    target = destination(before, module, slot)
    require(destination(after, module, slot) == target, "Location changed during capture.")
    pending = []
    first = state(before, target, mode, pending=pending)
    last = state(after, target, mode, pending=pending)
    ticks = after["sim"]["tick"] - before["sim"]["tick"]
    require(ticks > 0 and before["sim"]["hash"] != after["sim"]["hash"], "World did not advance.")
    timing = {}
    for key in ("cap_hits", "dropped_ms"):
        start, end = before["sim"][key], after["sim"][key]
        require(end >= start, f"Simulation counter went backwards: {key}.")
        timing[key] = {"at_load": start, "during_sample": end - start}
    frame = local(root, "scene.png")
    png(frame, size)
    if any(pending):
        raise WarmingUp(f"Pending pipelines at first and last sample: {pending}")
    return dict(slot=slot, mode=mode, origin=module, module=target, ticks=ticks, timing=timing,
                frame_sha256=hashlib.sha256(frame).hexdigest(),
                issues={k: max(first[k], last[k]) for k in ISSUES}, **amounts)


def compare(scenes, saves, slots=SLOTS, *, retry_warmup=False):
    rows = []
    for slot in sorted(slots):
        for mode in MODES:
            name = f"stage-base-{mode}-{slot[-2:]}"
            try:
                try:
                    row = check(scenes / name, saves, slot, mode)
                except WarmingUp:
                    if not retry_warmup:
                        raise
                    row = check(scenes / ("retry-" + name), saves, slot, mode)
                    row["retried"] = True
                rows.append(row)
            except (OSError, KeyError, TypeError, ValueError) as exc:
                raise ValueError(f"{name} failed. {exc}") from exc
    return rows


def main():
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    parser.add_argument("--scenes", type=Path, required=True)
    parser.add_argument("--saves", type=Path, required=True, help="chain test saves only")
    parser.add_argument("--retry-warmup", action="store_true", help="accept a checked second attempt after shader compilation")
    parser.add_argument("--write-report", action="store_true", help="create checked-loads.json for greencheck")
    args = parser.parse_args()
    root = args.scenes.resolve()
    rows = compare(root, args.saves.resolve(), retry_warmup=args.retry_warmup)
    report = json.dumps(rows, indent=2)
    if args.write_report:
        with (root / "checked-loads.json").open("x", encoding="utf-8") as file:
            file.write(report + "\n")
    else:
        print(report)


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError) as exc:
        sys.exit(f"Load check stopped. {exc}")
