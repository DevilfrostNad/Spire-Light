"""Generate and validate one scripted K1 camera input trial, without running a game."""
import argparse
import json
import math
from pathlib import Path
import sys

DEFAULTS = dict(photo_mode="F2", forward="KeyW", backward="KeyS", left="KeyA", right="KeyD",
                jump="Space", crouch="ControlLeft")
CASES = {
    "basic": ("advanced", "taa", {}),
    "jaremap": ("ja", "taa", dict(forward="KeyF", photo_mode="F6")),
    "left": ("advanced", "taa", dict(backward="BracketLeft")),
    "right": ("ja", "taa", dict(crouch="BracketRight")),
    "both": ("advanced", "taa", dict(left="BracketLeft", right="BracketRight", jump="Enter")),
    "scaled": ("advanced", "fsr_quality", {}),
}


def script(case):
    key = CASES[case][2].get("photo_mode", "F2")
    old = "ui keys tap F2; wait 1s; dump old; " if key != "F2" else ""
    return (f"wait world; wait 6s; wait 80f; dump before; {old}ui keys tap {key}; wait 3s; dump entered; "
            "ui keys tap KeyF BracketRight; wait 4s; dump coupled; ui keys tap BracketLeft; wait 8f; "
            "dump nearer; ui keys tap BracketRight; wait 8f; dump farther; ui keys tap Enter; wait 3s; "
            f"dump capture; ui keys tap {key}; wait 2s; dump resumed; quit")


def require(ok, message):
    if not ok:
        raise ValueError(message)


def verify(case, settings, manifest, facts):
    mode, aa, remap = CASES[case]
    require(manifest["headless"] is True and manifest["script"] == script(case), "Check the trial script.")
    require(settings["display.msaa"] == aa and all(
        settings["key." + key] == value for key, value in (DEFAULTS | remap).items()), "Check key bindings or AA.")
    initial, left, right, word = {
        "basic": (2, 2**0.75, 2, "[ ]: distance"),
        "jaremap": (None, None, None, "Focus unavailable (F bound)."),
        "left": (2, 2, 2**1.25, "]: farther"),
        "right": (2, 2**0.75, 2**0.75, "[: nearer"),
        "both": (2, 2, 2, "focus off (2.00 m)"),
        "scaled": (None, None, None, "Focus unavailable with scaling or FSR."),
    }[case]
    expected = dict(entered=None, coupled=initial, nearer=left, farther=right, capture=right)
    frozen = facts["entered"]["sim"]
    for tag in ["before", *(["old"] if case == "jaremap" else []), *expected, "resumed"]:
        state = facts[tag]
        sim, photo, pipelines = state["sim"], state["photo"], state["pipelines"]
        require(sim["module"] == "danm14aa" and state["duel"]["rules"] == mode, "Wrong scene or mode.")
        require(pipelines["total"] > 0 and pipelines["waiting"] == pipelines["failed"] == 0, "Shader state.")
        require(photo["on"] is (tag in expected), f"{tag}: wrong camera state.")
        value, want = photo["focus_m"], expected.get(tag)
        require(value is None if want is None else isinstance(value, (int, float))
                and math.isclose(value, want, abs_tol=1e-5), f"{tag}: unexpected focus.")
        if tag in expected:
            require(sim["tick"] == frozen["tick"] and sim["hash"] == frozen["hash"]
                    and len(sim["hash"]) == 64, "Simulation advanced in photo mode.")
            hint, shutter = photo["hints"]
            require("Left click" in shutter or "left click" in shutter, "Missing mouse hint.")
            require(("Enter" in shutter) == (case != "both"), "Incorrect shutter hint.")
            if tag == "coupled":
                require(word in hint, "Missing focus hint.")
                for bracket in "[]":
                    require((bracket in hint) == (bracket in word), "Unavailable bracket advertised.")
    require(facts["resumed"]["sim"]["tick"] > frozen["tick"], "Simulation did not resume.")


def main():
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    parser.add_argument("case", choices=CASES)
    parser.add_argument("--folder", type=Path, help="directory with the trial manifest and named dumps")
    parser.add_argument("--settings", type=Path, help="settings.json from this isolated run")
    args = parser.parse_args()
    if args.folder is None and args.settings is None:
        print(script(args.case))
        return
    if not args.folder or not args.settings:
        parser.error("Pass --folder and --settings together.")

    def read(path):
        return json.loads(path.read_text(encoding="utf-8-sig"))

    tags = ["before", "entered", "coupled", "nearer", "farther", "capture", "resumed"]
    if args.case == "jaremap":
        tags.append("old")
    verify(args.case, read(args.settings), read(args.folder / "manifest.json"),
           {tag: read(args.folder / (tag + ".json"))["facts"] for tag in tags})
    print(f"{args.case}: OK")


if __name__ == "__main__":
    try:
        main()
    except (OSError, KeyError, TypeError, ValueError) as exc:
        sys.exit(f"Photo input check stopped. {exc}")
