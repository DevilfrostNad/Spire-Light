"""Check one or more voiced K1 conversations without recording video.

Use --commands bastila (or trask, carth) for KJK --cmds. Run headless
with speech enabled, only the voice bus audible, echo off and KJK_MUTE=0.
Pass --mode classic --bastila LOGS [--trask LOGS --carth LOGS] to read
the results. Existing voice_clock voiced captures also work without RGB.

Measures the mixer against the envelope sent to the bound mouth rig.
This does not validate lip shapes, display latency or speaker latency.
"""
import argparse
import json
from pathlib import Path
import sys
import wave

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "characters"))
from speech_check import MODES, SHOTS, number, require, sample
import voice_clock as clock


COUNT, STEP, HZ = 52, 6, 125


def commands(actor):
    start = SHOTS[actor].ticks[0]
    script = f"wait world; tick {start}; wait 3s; wait 64f; dump first; "
    for i in range(COUNT):
        script += f"tick {start + (i+1)*STEP}; wait 4f; dump v{i:03}; "
    # Leave real PCM past the final measurement for the correlation window.
    return script + f"tick {start + COUNT*STEP + 52}; wait 4f; dump last; quit"


def folder(path):
    if (path / "audio.wav").is_file():
        return path.resolve()
    dirs = list(path.glob("home/logs/*/audio.wav"))
    require(len(dirs) == 1, "Expected exactly one headless audio capture.")
    return dirs[0].parent.resolve()


def recipe(actor, script):
    start = SHOTS[actor].ticks[0]
    if script == commands(actor):
        return "ticks", [(f"v{i:03}", start + (i+1)*STEP) for i in range(COUNT)], start + COUNT*STEP + 52
    for fps in (24, 30, 60):
        if script == clock.commands(actor, fps, False):
            # Use just the equivalent short interval of an archived recording.
            # Frame zero is held while "tick run" takes effect. Actual timing
            # comes from the mixer's captured_s, never from nominal fps.
            return f"archive-{fps}", [(f"v{round((i+1)*STEP*fps/HZ):03}", None)
                                     for i in range(COUNT)], None
    raise ValueError("Unexpected capture commands or speaker.")


def read(path):
    require(path.is_file() and path.stat().st_size <= 8 * 1024 * 1024, f"Missing or oversized {path.name}.")
    try:
        return json.loads(path.read_bytes())
    except ValueError as exc:
        raise ValueError(f"Invalid {path.name}.") from exc


def check(actor, mode, root):
    shot = SHOTS[actor]
    manifest = read(root / "manifest.json")
    require(manifest["headless"] is True and manifest["git"] == clock.ENGINE
            and manifest["render_adapter"], "Unexpected KJK capture.")
    kind, labels, end = recipe(actor, manifest["script"])
    pcm = clock.read_audio(root / "audio.wav")
    previous, identity = None, None
    stamps, levels, delta = [], [], []
    for label, expected in [("first", shot.ticks[0]), *labels, ("last", end)]:
        doc = read(root / f"{label}.json")
        row, frame = doc["facts"], doc["frame"]
        sim, dialog, sound = row["sim"], row["dialogue"], row["sound"]
        tick = sim["tick"]
        require(type(tick) is int and type(frame) is int and sim["source"] == "live"
                and sim["hz"] == HZ and sim["cap_hits"] == sim["dropped_ms"] == 0
                and not sim["script_faults"] and not row["ui"]["refusals"]
                and row["photo"]["on"] is False and row["render_adapter"] == manifest["render_adapter"],
                f"{label} failed simulation or rendering checks.")
        try:
            voice = sample(row, shot, mode, tick if expected is None else expected, True)
        except ValueError as exc:
            raise ValueError(f"{label} {exc}") from exc
        t, ms = sound["captured_s"], sound["clock_ms"]
        require(sound["output"] == "Capture" and sound["echo"] == 0 and number(t) and number(ms)
                and 0 <= t <= (len(pcm)//2 + 1)/clock.RATE, f"{label} has no usable mixer clock.")
        current = (dialog["mouth"]["speaker"], dialog["said"], voice["duration"])
        if previous is None:
            identity, origin = current, ms - t*1000
        else:
            require(frame > previous[0] and tick >= previous[1] and t >= previous[2]
                    and voice["at"] >= previous[3] - 0.01, f"{label} moved backwards.")
        require(current == identity and abs(ms - t*1000 - origin) < 0.05,
                f"{label} changed line, speaker or mixer timebase.")
        previous = frame, tick, t, voice["at"]
        if label.startswith("v"):
            stamps.append(t)
            levels.append(voice["envelope"])
            delta.append(t - voice["at"])
    spread = 1000 * (max(delta) - min(delta))
    require(spread <= 20, "Excessive jitter in line clock.")
    mid = COUNT // 2
    early = clock.offset(pcm, stamps[:mid], levels[:mid])
    late = clock.offset(pcm, stamps[mid:], levels[mid:])
    return dict(actor=actor, mode=mode, capture=kind, lip_keys=shot.keys, samples=COUNT,
                clock_spread_ms=round(spread, 2), early=early, late=late,
                shift_ms=late["lag_ms"] - early["lag_ms"])


def batch(mode, sources):
    require(sources, "Supply at least one conversation.")
    dirs, results = set(), []
    for actor, path in sources.items():
        try:
            root = folder(path)
            require(root not in dirs, "Each speaker needs a separate capture.")
            dirs.add(root)
            results.append(check(actor, mode, root))
        except ValueError as exc:
            raise ValueError(f"{actor} — {exc}") from exc
        except (OSError, EOFError, TypeError, KeyError, wave.Error) as exc:
            raise ValueError(f"{actor} — incomplete or unreadable local capture.") from exc
    return results


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    cli.add_argument("--commands", choices=SHOTS)
    cli.add_argument("--mode", choices=MODES, default="classic")
    for name in SHOTS:
        cli.add_argument("--" + name, type=Path, action="append", metavar="LOGS")
    args = cli.parse_args()
    inputs = {k: getattr(args, k) for k in SHOTS if getattr(args, k)}
    if any(len(paths) != 1 for paths in inputs.values()) or bool(args.commands) == bool(inputs):
        cli.error("Use --commands alone or one directory per speaker.")
    try:
        if args.commands:
            print(commands(args.commands))
        else:
            print(json.dumps(batch(args.mode, {k: paths[0] for k, paths in inputs.items()}), indent=2))
    except ValueError as exc:
        cli.error(str(exc))
