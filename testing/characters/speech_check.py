"""Validate a pair of K1 lip-animation tests without exporting lines or images."""
import argparse
from dataclasses import dataclass
import json
import math
from pathlib import Path
import re


@dataclass(frozen=True)
class Shot:
    module: str
    character: str
    dialog: str
    entry: int
    keys: int
    ticks: tuple
    camera: str


SHOTS = {
    "trask": Shot("end_m01aa", "end_trask", "end_trask01", 57, 81,
                  (4550, 4660, 4780, 4870), "15.58 20.13 0.30 4 -1 37"),
    "carth": Shot("tar_m02af", "carth", "tar02_carbast", 0, 49,
                  (192994, 193064, 193149, 193233), "80.16 134.97 1.66 -69 1 32"),
    "bastila": Shot("danm13", "bastila", "bastila", 12, 41,
                    (287598, 287681, 287776, 287868), "181.58 75.31 14.17 172 1 32"),
}
MODES = {"classic": ("kjk.kotor.classic_rtwp", "GroundNav", "OdysseyNative"),
         "ja": (None, "JaDefault", "JaHybrid")}


def require(ok, message):
    if not ok:
        raise ValueError(message)


def commands(shot):
    script = "wait world; "
    for i, tick in enumerate(shot.ticks):
        script += f"tick {tick}; camera {shot.camera}; "
        if i == 0:
            script += "wait 3s; "
        script += f"wait 48f; dump s{i}; screenshot face{i}; "
    return script + "wait 25f; screenshot repeat; dump s4; tick run; wait 400ms; dump s7; quit"


def number(value):
    return type(value) in (float, int) and math.isfinite(value)


def sample(facts, shot, mode, tick, enabled):
    sim, dialog, pipe = facts["sim"], facts["dialogue"], facts["pipelines"]
    me = facts["rtwp"]["me"]
    require(sim["tick"] == tick and sim["module"] == shot.module
            and re.fullmatch("[a-f0-9]{64}", sim["hash"]), "Wrong scene or tick.")
    require((facts["rtwp"]["mode"], me["locomotion"], me["rig"]) == MODES[mode], "Wrong combat mode.")
    require(pipe["total"] > 0 and pipe["failed"] == pipe["waiting"] == 0, "Pipelines not ready.")
    require((dialog["dialog"], dialog["entry"], dialog["lip_keys"]) == (shot.dialog, shot.entry, shot.keys)
            and dialog["voiced"] is True, "Wrong dialogue entry or missing voice.")
    mouth = dialog["mouth"]
    speakers = [c["who"] for c in facts["characters"]["roster"] if c["id"] == mouth["speaker"]]
    require(speakers == [shot.character] and mouth["posed"] is True and mouth["bound"] is True
            and mouth["coarticulation"] is enabled, "Wrong speaker or facial animation state.")
    voice = dialog.get("speech_sample")
    if not enabled:
        require(voice is None, "Unexpected voice sample in the reference.")
        return None
    require(isinstance(voice, dict) and all(number(voice.get(k)) for k in ("at", "duration", "envelope"))
            and 0 <= voice["at"] <= voice["duration"] and 0 <= voice["envelope"] <= 1,
            "Missing or invalid voice sample.")
    return voice


def read(folder, shot, mode, enabled):
    manifest = json.loads((folder / "manifest.json").read_bytes())
    require(manifest["script"] == commands(shot) and manifest["headless"] is True,
            "Capture recipe does not match the test.")
    docs, audio = [], []
    for i, tick in enumerate((*shot.ticks, shot.ticks[-1])):
        facts = json.loads((folder / f"s{i}.json").read_bytes())["facts"]
        audio.append(sample(facts, shot, mode, tick, enabled))
        q = facts["dialogue"]
        docs.append((facts["sim"]["hash"], q["said"], q["mouth"]["speaker"], facts["render_adapter"]))
        image = folder / (f"face{i}.png" if i < 4 else "repeat.png")
        with image.open("rb") as f:
            require(f.read(24) == bytes.fromhex("89504e470d0a1a0a0000000d4948445200000500000002d0"),
                    "Expected the 1280 by 720 capture.")
    require(docs[3] == docs[4], "Scene changed on repeat.")
    resumed = json.loads((folder / "s7.json").read_bytes())["facts"]
    require(resumed["sim"]["tick"] > shot.ticks[-1], "World failed to resume.")
    if enabled:
        require(len({v["duration"] for v in audio}) == 1
                and all(b["at"] > a["at"] for a, b in zip(audio[:3], audio[1:4]))
                and len({v["envelope"] for v in audio[:4]}) > 1, "Voice did not progress.")
    return docs, audio


def check(shot, mode, off, on):
    reference, _ = read(off, shot, mode, False)
    active, voice = read(on, shot, mode, True)
    require(reference == active, "Unmatched game state, speaker, line or adapter.")
    return {"character": shot.character, "mode": mode, "samples": 4, "lip_keys": shot.keys,
            "duration": round(voice[0]["duration"], 3),
            "envelope": [round(v["envelope"], 3) for v in voice[:4]],
            "repeat_offset_ms": round(abs(voice[3]["at"] - voice[4]["at"]) * 1000, 2)}


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    cli.add_argument("character", choices=SHOTS)
    cli.add_argument("--mode", choices=MODES, default="classic")
    cli.add_argument("--off", type=Path)
    cli.add_argument("--on", type=Path)
    a = cli.parse_args()
    scene = SHOTS[a.character]
    if not a.off and not a.on:
        print(commands(scene))
    elif a.off and a.on:
        print(json.dumps(check(scene, a.mode, a.off, a.on)))
    else:
        cli.error("Supply both comparison folders or neither.")
