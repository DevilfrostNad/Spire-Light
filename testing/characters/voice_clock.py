"""Measure in-engine speech timing from three local K1 captures. No audio is exported."""
import argparse
from array import array
import json
import math
from pathlib import Path
import statistics
import sys
import wave

from speech_check import MODES, SHOTS, number, require, sample


RATE = 44100
BIN = RATE // 100
LIMIT = 180
WINDOW = [((1 - (i / 8) ** 2) ** 2) for i in range(-7, 7)]
VOICE_FRAMES = {"trask": 146, "carth": 120, "bastila": 76}
ENGINE = "5a13aa7ed31306242c46bd0d2c51ba545148d944-dirty"


def counts(actor, fps):
    require(fps in (24, 30, 60), "Unsupported capture rate.")
    return math.floor(VOICE_FRAMES[actor] * fps / 24 + 0.5), round(32 * fps / 24)


def commands(actor, fps, photo):
    n, split = counts(actor, fps)
    script = (f"wait world; tick {SHOTS[actor].ticks[0]}; wait 3s; wait 64f; dump first; "
              f"roll line {fps}fps; tick run; ")
    for i in range(n):
        if i == split and photo:
            script += (f"ui keys tap F2; wait 6f; dump entered; wait {fps}f; dump paused; "
                       "ui keys tap F2; wait 5f; dump left; ")
        script += f"dump v{i:03}; "
    return script + "cut; dump last; quit"


def read_audio(path):
    with wave.open(str(path), "rb") as wav:
        n = wav.getnframes()
        require(wav.getframerate() == RATE and wav.getsampwidth() == wav.getnchannels() == 2
                and wav.getcomptype() == "NONE" and 0 < n <= RATE * 120, "Expected stereo PCM16 at 44.1 kHz.")
        data = array("h", wav.readframes(n))
    if sys.byteorder != "little":
        data.byteswap()
    require(len(data) == n * 2, "Incomplete capture.")
    return data


def smooth(samples, times):
    # Recreate the speech envelope from the *mixed* voice bus. The clip
    # itself is unavailable here. Estimate the reference on this segment.
    begin = int(times[0] * 100) - 30
    end = int(times[-1] * 100) + 31
    require(0 <= begin and end * BIN * 2 <= len(samples), "Insufficient audio around measured segment.")
    rms = []
    for i in range(begin, end):
        chunk = samples[i * 2 * BIN:(i+1) * 2 * BIN]
        rms.append(math.sqrt(sum(x * x for x in chunk) / len(chunk)))
    values = sorted(rms[30:-30])
    ref = values[len(values) * 95 // 100]
    require(ref > 1, "Silent voice segment.")
    y = [min(1.0, math.sqrt(max(0, v / ref - 0.015) * 1.1)) for v in rms]
    total = sum(WINDOW)
    return begin + 7, [sum(a*b for a, b in zip(WINDOW, y[i:i+14])) / total for i in range(len(y)-13)]


def offset(samples, times, envelope):
    require(len(times) == len(envelope) >= 24 and all(number(t) for t in times + envelope)
            and all(a <= b for a, b in zip(times, times[1:])) and times[-1] - times[0] >= 1.0
            and statistics.pstdev(envelope) > 0.02, "Insufficient speech variation or bad timebase.")
    # cut may leave less than a full search window at the end of the WAV.
    # Compare every lag over the same subset. Never extrapolate missing PCM.
    common = [(t, v) for t, v in zip(times, envelope)
              if t >= 0.30 and t + 0.31 <= len(samples)/(2*RATE)]
    require(len(common) >= 24 and len(common) >= 0.8*len(times)
            and common[-1][0] - common[0][0] >= 1.0, "Insufficient audio around measured segment.")
    times, envelope = zip(*common)
    origin, bins = smooth(samples, times)

    def at(x):
        i = math.floor(x)
        return bins[i] + (bins[i+1] - bins[i]) * (x-i)

    # speech.rs uses the centres of 10 ms bins and anticipates by 18 ms.
    xs = [t * 100 - origin + 1.8 - 0.5 for t in times]
    corr = {}
    for lag in range(-LIMIT, LIMIT + 1):
        try:
            corr[lag] = statistics.correlation(envelope, [at(x + lag / 10) for x in xs])
        except statistics.StatisticsError:
            corr[lag] = -1
    best = max(corr, key=corr.get)
    require(abs(best) < LIMIT and corr[best] >= 0.90, "Speech and audio could not be matched reliably.")
    return dict(matched=len(common), lag_ms=best, r=round(corr[best], 4), r_zero=round(corr[0], 4))


def check_roll(folder, n, fps, photo):
    count = n + 2 + (fps + 19 if photo else 0)
    expected = ["640x360", *(str(i*1000//fps) for i in range(count))]
    require((folder / "line.txt").read_text(encoding="ascii").splitlines() == expected
            and (folder / "line.rgb").stat().st_size == count * 640 * 360 * 3, "Incomplete or mistimed roll.")


def pause(entered, paused, left, pcm, fps):
    def state(row):
        return row["sim"]["tick"], row["sim"]["hash"], row["dialogue"]["speech_sample"]

    require(all(row["photo"]["on"] is True and row["photo"]["speed"] == "Stopped"
                for row in (entered, paused)) and state(entered) == state(paused), "World or voice moved on pause.")
    require(left["photo"]["on"] is False and left["sim"]["tick"] > paused["sim"]["tick"]
            and state(left)[2]["at"] > state(paused)[2]["at"], "Failed to resume the same line.")
    start, end = [round(row["sound"]["captured_s"] * RATE) for row in (entered, paused)]
    require(0 <= start < end <= len(pcm)//2 and abs(end - start - (fps+2)*RATE/fps) <= 2,
            "Incomplete pause interval.")
    require(not any(pcm[start*2:end*2]), "Voice audible during pause.")
    return round(1000 * (end-start) / RATE, 2)

def read(folder, actor, mode, fps, kind):
    photo = kind == "photo"
    n, split = counts(actor, fps)
    shot = SHOTS[actor]
    manifest = json.loads((folder / "manifest.json").read_bytes())
    require(manifest["script"] == commands(actor, fps, photo) and manifest["headless"] is True
            and manifest["git"] == ENGINE, "Unexpected KJK capture recipe.")
    check_roll(folder, n, fps, photo)
    pcm = read_audio(folder / "audio.wav")
    require(any(pcm) == (kind != "quiet"), "Unexpected signal on the voice bus.")
    rows, marks, identity = [], {}, None
    stamps, ticks, clips, levels = [], [], [], []
    labels = [f"v{i:03}" for i in range(n)]
    if photo:
        labels[split:split] = ["entered", "paused", "left"]
    for label in ["first", *labels]:
        doc = json.loads((folder / (label + ".json")).read_bytes())
        row = doc["facts"]
        tick = row["sim"]["tick"]
        voice = sample(row, shot, mode, shot.ticks[0] if label == "first" else tick, True)
        sound = row["sound"]
        current = (row["dialogue"]["mouth"]["speaker"], voice["duration"], row["dialogue"]["said"],
                   row["render_adapter"])
        t, clock = sound["captured_s"], sound["clock_ms"]
        require(sound["output"] == "Capture" and sound["echo"] == 0 and number(t) and number(clock)
                and 0 <= t <= len(pcm)/(2*RATE) + 1/RATE, "Invalid captured sound time or bus.")
        if label == "first":
            identity = current
            first_hash = row["sim"]["hash"]
            origin = clock - t*1000
        require(current == identity and abs(clock - t*1000 - origin) < 0.05, "Line, device or clock changed.")
        if rows:
            require(doc["frame"] > rows[-1][0] and t >= rows[-1][1] and tick >= rows[-1][2]
                    and voice["at"] >= rows[-1][3] - 0.01, "Frame or clock went backwards.")
        rows.append((doc["frame"], t, tick, voice["at"]))
        if label in ("entered", "paused", "left"):
            marks[label] = row
        else:
            require(row["photo"]["on"] is False, "Unexpected photo state.")
        if label.startswith("v"):
            stamps.append(t)
            ticks.append(tick)
            clips.append(voice["at"])
            levels.append(voice["envelope"])
    out = dict(samples=n, held_ticks=sum(a == b for a, b in zip(ticks, ticks[1:])))
    if photo:
        require(rows[split][1] <= marks["entered"]["sound"]["captured_s"] and
                rows[split][2] < marks["entered"]["sim"]["tick"], "No motion before pause.")
        out["silent_pause_ms"] = pause(marks["entered"], marks["paused"], marks["left"], pcm, fps)
    for name, segment in (("before", slice(0, split)), ("after", slice(split, n))):
        ts, at = stamps[segment], clips[segment]
        delta = [t-v for t, v in zip(ts, at)]
        require((max(delta)-min(delta))*1000 <= 20, "Excessive jitter in line clock.")
        if kind != "quiet":
            out[name] = offset(pcm, ts, levels[segment])
            out[name]["clock_spread_ms"] = round((max(delta)-min(delta))*1000, 2)
    return (identity, first_hash), out


def check(actor, mode, fps, quiet, voiced, photo):
    require(len({p.resolve() for p in (quiet, voiced, photo)}) == 3, "Need three separate captures.")
    results = {}
    scenes = []
    for kind, folder in (("quiet", quiet), ("voiced", voiced), ("photo", photo)):
        scene, results[kind] = read(folder, actor, mode, fps, kind)
        scenes.append(scene)
    require(scenes[0] == scenes[1] == scenes[2], "Mismatched first state, voice or adapter.")
    for kind in ("voiced", "photo"):
        r = results[kind]
        r["shift_ms"] = r["after"]["lag_ms"] - r["before"]["lag_ms"]
    return dict(actor=actor, mode=mode, fps=fps, runs=results)


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    cli.add_argument("actor", choices=SHOTS)
    cli.add_argument("--fps", type=int, choices=(24, 30, 60), default=24)
    cli.add_argument("--mode", choices=MODES, default="classic")
    cli.add_argument("--quiet", type=Path)
    cli.add_argument("--voiced", type=Path)
    cli.add_argument("--photo", type=Path)
    a = cli.parse_args()
    if all((a.quiet, a.voiced, a.photo)):
        print(json.dumps(check(a.actor, a.mode, a.fps, a.quiet, a.voiced, a.photo), indent=2))
    elif not any((a.quiet, a.voiced, a.photo)):
        print(commands(a.actor, a.fps, False))
        print(commands(a.actor, a.fps, True))
    else:
        cli.error("Supply all three capture folders or none.")
