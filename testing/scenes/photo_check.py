"""Audit one isolated Dantooine photo-mode sequence. No screenshots are uploaded."""
import argparse
import json
import math
from pathlib import Path
import re


STEP = 2 ** 0.25
MAIN = dict(before=False, entered=None, focus=2, farther=2*STEP, reset=2,
            capture=2, unfocused=None, resumed=False)
LIMITS = dict(before=False, focus=2, near=0.5, far=32, exit=False, again=None, resumed=False)


def require(ok, message):
    if not ok:
        raise ValueError(message)


def verify(rows, mode, profile):
    require(mode in ("classic", "ja") and profile in ("native", "fsr", "limits"), "Unknown profile.")
    plan = LIMITS if profile == "limits" else MAIN
    native = profile != "fsr"
    pause = None
    last_tick = -1
    freezes = []
    for name, distance in plan.items():
        data = rows[name]
        shot, sim, shaders = data["photo"], data["sim"], data["pipelines"]
        active = distance is not False
        expect = distance if active and native else None
        actual = shot["focus_m"]
        require(sim["module"] == "danm14aa" and data["duel"]["rules"] == ("ja" if mode == "ja" else "advanced"),
                f"{name}: wrong stage or combat rules")
        require(shaders["failed"] == shaders["waiting"] == 0, f"{name}: unfinished or failed shaders")
        require(shot["on"] is active and shot["native_size"] is native, f"{name}: wrong camera or resolution")
        if not native:
            fsr = data["fsr"]
            require(fsr["state"] == "ready" and fsr["holds_context"] is True and not fsr["failures"]
                    and not fsr["fallback"], f"{name}: FSR unavailable")
        if expect is None:
            require(actual is None, f"{name}: unexpected lens")
        else:
            require(type(actual) in (float, int) and math.isclose(actual, expect, abs_tol=0.00001),
                    f"{name}: unexpected focus distance")
        tick, digest = sim["tick"], sim["hash"]
        require(type(tick) is int and tick >= 0 and re.fullmatch("[0-9a-f]{64}", digest),
                f"{name}: invalid tick or hash")
        if active:
            require(shot["speed"] == "Stopped" and shot["shot"], f"{name}: missing photo pose")
            current = (tick, digest, shot["shot"])
            if pause is None:
                require(tick >= last_tick, f"{name}: clock regressed")
                freezes.append(tick)
                pause = current
            require(current == pause, f"{name}: scene or camera moved")
        else:
            require(shot["shot"] is None and tick > last_tick, f"{name}: play did not resume")
            pause = None
        last_tick = tick
    return dict(mode=mode, profile=profile, paused_ticks=freezes, resumed=last_tick)


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    cli.add_argument("directory", type=Path)
    cli.add_argument("--mode", choices=("classic", "ja"), required=True)
    cli.add_argument("--profile", choices=("native", "fsr", "limits"), required=True)
    args = cli.parse_args()
    names = LIMITS if args.profile == "limits" else MAIN
    try:
        samples = {n: json.loads((args.directory / (n + ".json")).read_bytes())["facts"] for n in names}
        print(json.dumps(verify(samples, args.mode, args.profile)))
    except (OSError, KeyError, TypeError, ValueError) as error:
        cli.error(str(error))
