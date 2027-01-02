from array import array
import json
from pathlib import Path
import random
import sys
import tempfile
import unittest
import wave

import batch_check as b


def fixture(root, actor, mode, lag=0):
    root.mkdir(parents=True)
    shot = b.SHOTS[actor]
    script = b.commands(actor)
    manifest = dict(git=b.clock.ENGINE, script=script, headless=True, render_adapter="fixture")
    (root / "manifest.json").write_text(json.dumps(manifest))
    # Synthetic stereo blocks with a variable amplitude, no game assets.
    rng = random.Random(17)
    pcm = array("h")
    for _ in range(400):
        x = rng.choice([100, 800, 2000, 6000, 9000])
        pcm.extend(array("h", [x, -x]) * b.clock.BIN)
    origin, bins = b.clock.smooth(pcm, [0.5, 3.6])
    if sys.byteorder != "little":
        pcm.byteswap()
    with wave.open(str(root / "audio.wav"), "wb") as stream:
        stream.setparams((2, 2, b.clock.RATE, 0, "NONE", ""))
        stream.writeframes(pcm.tobytes())
    combat, move, rig = b.MODES[mode]
    start = shot.ticks[0]
    _, labels, end = b.recipe(actor, script)
    for i, (name, tick) in enumerate([("first", start), *labels, ("last", end)]):
        t = 0.6 + (tick - start) / 125
        x = t * 100 + lag / 10 + 1.3 - origin
        j = int(x)
        amplitude = bins[j] + (bins[j+1] - bins[j]) * (x - j)
        facts = dict(
            render_adapter="fixture", photo=dict(on=False), ui=dict(refusals=[]),
            sim=dict(tick=tick, module=shot.module, source="live", hz=125, hash=f"{tick:064x}",
                     dropped_ms=0, cap_hits=0, script_faults=[]),
            rtwp=dict(mode=combat, me=dict(locomotion=move, rig=rig)),
            pipelines=dict(total=3, failed=0, waiting=0),
            characters=dict(roster=[dict(id=4, who=shot.character)]),
            dialogue=dict(dialog=shot.dialog, entry=shot.entry, lip_keys=shot.keys, voiced=True, said="line",
                          mouth=dict(bound=True, posed=True, coarticulation=True, speaker=4),
                          speech_sample=dict(at=t-0.1, duration=5, envelope=amplitude)),
            sound=dict(output="Capture", echo=0, captured_s=t, clock_ms=1000*t+10))
        (root / (name + ".json")).write_text(json.dumps(dict(frame=20+i*3, facts=facts)))


class SpeechBatch(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)

    def test_recipes(self):
        for actor in b.SHOTS:
            cmd = b.commands(actor)
            self.assertEqual(cmd.count("dump v"), 52)
            for token in ("roll ", "cut;", "film ", "screenshot ", "anim "):
                self.assertNotIn(token, cmd)
            for fps in (24, 30, 60):
                _, labels, _ = b.recipe(actor, b.clock.commands(actor, fps, False))
                self.assertEqual(len(set(labels)), 52)
                self.assertLess(int(labels[-1][0][1:]), b.clock.counts(actor, fps)[0])
                with self.assertRaises(ValueError):
                    b.recipe(actor, b.clock.commands(actor, fps, True))
            with self.assertRaises(ValueError):
                b.recipe(actor, cmd.replace("wait 4f", "wait 8f"))

    def test_three_speakers_and_signed_delay(self):
        paths = {actor: self.root / actor for actor in b.SHOTS}
        for actor, path in paths.items():
            fixture(path / "home/logs/run", actor, "ja", 19)
        results = b.batch("ja", paths)
        self.assertEqual([r["lip_keys"] for r in results], [81, 49, 41])
        for r in results:
            self.assertEqual(r["shift_ms"], 0)
            self.assertEqual(r["early"]["lag_ms"], 19)
            self.assertEqual(r["late"]["matched"], 26)
        with self.assertRaises(ValueError):
            b.batch("classic", paths)
        with self.assertRaises(ValueError):
            b.batch("ja", {"trask": paths["trask"], "carth": paths["trask"]})

    def test_invalid_facts(self):
        folder = self.root / "sample"
        fixture(folder, "carth", "classic")
        path = folder / "v012.json"
        original = path.read_bytes()
        for section, key, wrong in (("sim", "tick", 192994), ("sim", "script_faults", ["x"]),
                                    ("pipelines", "waiting", 1), ("sound", "clock_ms", 0),
                                    ("sound", "output", "Device"), ("dialogue", "lip_keys", 0),
                                    ("dialogue", "said", "another"), ("photo", "on", True),
                                    ("mouth", "posed", False), ("mouth", "speaker", 5),
                                    ("speech_sample", "at", 0.1), ("speech_sample", "envelope", None)):
            doc = json.loads(original)
            row = doc["facts"]
            if section in ("mouth", "speech_sample"):
                row = row["dialogue"]
            row[section][key] = wrong
            path.write_text(json.dumps(doc))
            with self.subTest(section=section, key=key), self.assertRaises(ValueError):
                b.batch("classic", {"carth": folder})
        path.unlink()
        with self.assertRaises(ValueError):
            b.batch("classic", {"carth": folder})

    def test_quiet_bus_and_missing_inputs(self):
        folder = self.root / "quiet"
        fixture(folder, "bastila", "classic")
        with wave.open(str(folder / "audio.wav"), "wb") as out:
            out.setparams((2, 2, b.clock.RATE, 0, "NONE", ""))
            out.writeframes(bytes(b.clock.RATE * 4 * 4))
        with self.assertRaisesRegex(ValueError, "Silent voice"):
            b.batch("classic", {"bastila": folder})
        with self.assertRaises(ValueError):
            b.batch("classic", {})


if __name__ == "__main__":
    unittest.main()
