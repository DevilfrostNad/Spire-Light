"""Check a K1 Undercity elevator crossing, starting just outside the grate."""
import argparse
import json
from pathlib import Path

from check_equipment import RULES, require
from passage import COLOURS, RESOURCE


def script(mode):
    parts = ["wait world", "wait 2500ms", "ui look to 187 4"]
    if mode == "ja":
        parts += ["wait 500ms", "ui look to 187 4"]
    parts += ["wait 1500ms", "dump close", "screenshot close", "ui keys hold KeyW",
              "wait 300ms", "dump approach", "screenshot approach", "wait 300ms", "ui keys up KeyW",
              "wait 500ms", "dump use", "screenshot use"]
    if mode == "classic":
        parts += ["ui cursor on tar04_elevdoor 1.1", "wait 10f", "ui mouse tap left", "wait 400ms"]
    parts += ["wait 6s", "dump beyond", "screenshot beyond", "quit"]
    return "; ".join(parts)


def check(run, mode, mapped):
    meta = json.loads((run / "manifest.json").read_bytes())
    require(meta["headless"] and meta["script"] == script(mode) and meta["render_adapter"],
            "wrong approach script or missing renderer")
    previous, first = -1, None
    for name in ("close", "approach", "use", "beyond"):
        f = json.loads((run / (name + ".json")).read_bytes())["facts"]
        sim = f["sim"]
        try:
            require((f["duel"]["rules"], f["rtwp"]["mode"]) == RULES[mode], "wrong combat mode")
            loading = mode == "ja" and name in ("approach", "use") and f["lifecycle"]["loading_screen"]
            require(f["ui"]["window"] == [1280, 720] and
                    f["ui"]["screens"] == (["loading"] if loading else []), "wrong window or menu open")
            require(not sim["script_faults"] and sim["tick"] > previous, "script fault or stopped clock")
            previous = sim["tick"]
            p = f["pipelines"]
            require(p["failed"] == 0 and (loading or (p["total"] > 0 and p["waiting"] == 0)),
                    "renderer not ready")
            # During the walk, the JA transition can already be in progress.
            if name == "close" or (mode == "classic" and name != "beyond"):
                require(sim["module"] == "tar_m04aa", "not in the Undercity")
                require(f["scene"]["missing_textures"] == ([] if mapped else [RESOURCE]),
                        "unexpected lightmap state")
            if name == "close":
                first = f["play"]["soles_m"]
                door = f["transition"]
                require(door and door["kind"] == "Door" and door["module"] == "tar_m03aa",
                        "not facing the lift")
                require(abs(first[0] - 180.88) < 0.1 and abs(first[1] - 166.53) < 0.1,
                        "unexpected starting point")
            if name == "approach":
                require(f["play"]["soles_m"][0] < first[0] - 0.1, "did not approach the lift")
            if name == "beyond":
                life = f["lifecycle"]
                require(sim["module"] == "tar_m03aa" and not life["loading_screen"] and
                        not life["declined"] and life["installing"] is None and
                        any(step["module"] == sim["module"] and step.get("arrival") == "tar03_sw03aaa"
                            for step in life["installs"]), "did not arrive in the Lower City")
        except ValueError as exc:
            raise ValueError(f"{name}: {exc}") from exc
    return {"from": "tar_m04aa", "to": "tar_m03aa", "mode": mode, "map_present": mapped}


def main():
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    parser.add_argument("--mode", choices=RULES, required=True)
    parser.add_argument("--script", action="store_true")
    parser.add_argument("--level", choices=("plain", *COLOURS))
    parser.add_argument("run", nargs="?", type=Path)
    args = parser.parse_args()
    if args.script:
        print(script(args.mode))
    elif not args.run or not args.level:
        parser.error("supply a run folder and --level, or use --script")
    else:
        try:
            print(json.dumps(check(args.run, args.mode, args.level != "plain")))
        except (ValueError, KeyError, TypeError, IndexError, OSError) as exc:
            parser.error(str(exc))


if __name__ == "__main__":
    main()
