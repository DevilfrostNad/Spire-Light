"""Synthetic dev.16 traces, two camera angles and small RGB test images."""
from contextlib import redirect_stdout
from io import StringIO
import json
from pathlib import Path
import tempfile
import unittest

from PIL import Image

import gear_check as gear


PROFILES = ("clean", "first", "second", "third")
KEEP = {"c_drdprot": "body", "pfbcm": "body", "pmhc04": "head", "pmbbm": "body",
        "w_blstrpstl_001": "weapon", "w_blstrcrbn_002": "weapon"}


def trace(replaced, models=None):
    rows = ["INFO pipelines: pipeline warm-up: 115 pipelines in 1361 ms (24 stand-ins)"]
    for model, kind in gear.TARGETS.items():
        if models is not None and model not in models:
            continue
        event = (f"preserved {KEEP[model]} {model} source=external-or-unknown" if replaced and model in KEEP
                 else f"detail {model} kind={kind} added=7")
        rows.append("INFO kjk_game::viewer: Spire Light " + event)
    return "\n".join(rows) + "\n"


def frame(mode, angle):
    rules, rtwp = gear.MODES[mode]
    return dict(sim=dict(hash=("a" if mode == "classic" else "b") * 64, tick=375, module="tar_m02ac",
                         script_faults=[], cap_hits=0), duel=dict(rules=rules), rtwp=dict(mode=rtwp),
                ui=dict(refusals=[], window=[8, 6]), pipelines=dict(total=9, failed=0, waiting=0),
                scene=dict(creature_refusals=[]), fade=dict(alpha=0),
                camera_frame=dict(camera_at=[0, 0, 1], view=[0, angle, 0], fov=80))


class GearCheck(unittest.TestCase):
    def test_exact_traces(self):
        gear.events(trace(False), False, False)
        gear.events(trace(True), True, False)
        gear.events("INFO no detail", False, True)
        for log, replaced, silent in [
                (trace(False), False, True), (trace(True), True, True),
                (trace(False), True, False), (trace(True), False, False),
                (trace(True) + trace(False), True, False),
                (trace(True).replace("body c_drdprot", "head c_drdprot"), True, False),
                (trace(True).replace("source=external-or-unknown", "source=external"), True, False),
                (trace(False).replace("kind=Body", "kind=Head"), False, False),
                (trace(False).replace("added=7", "added=0"), False, False),
                ("ERROR renderer failed", False, True), ("session runs on stand-ins", False, True)]:
            with self.subTest(replaced=replaced, silent=silent), self.assertRaises(ValueError):
                gear.events(log, replaced, silent)
        for required in (gear.PRIMARY, gear.ARMOR):
            for replaced in (False, True):
                for control in ("w_vbroshort_001", "c_drdwar", "pfbem"):
                    models = required | {control}
                    self.assertEqual(gear.events(trace(replaced, models), replaced, False, required), models)
                with self.assertRaisesRegex(ValueError, "штатного контроля"):
                    gear.events(trace(replaced, required), replaced, False, required)
                for name in required:
                    with self.subTest(missing=name), self.assertRaises(ValueError):
                        gear.events(trace(replaced, gear.TARGETS.keys() - {name}), replaced, False, required)

    def test_optional_models_still_require_the_right_decision(self):
        body = "preserved body pfbcm source=external-or-unknown"
        for required in (gear.PRIMARY, gear.ARMOR):
            for model in ("pfbem", "c_drdwar", "pfhc01", "comm_b_m", "w_vbroshort_001"):
                kind = gear.TARGETS[model].lower()
                message = f"preserved {'body' if kind == 'droid' else kind} {model}"
                with self.subTest(model=model), self.assertRaisesRegex(ValueError, model):
                    gear.events(trace(True, (required | gear.GEAR_CONTROLS) - {model})
                                + f"Spire Light {message} source=external-or-unknown",
                                True, False, required)
        with self.assertRaisesRegex(ValueError, "pfbcm"):
            gear.events(trace(True, gear.PRIMARY) + "Spire Light detail pfbcm kind=Body added=7", True, False)
        with self.assertRaisesRegex(ValueError, "pfbcm"):
            gear.events(trace(False, gear.PRIMARY) + "Spire Light " + body, False, False)
        with self.assertRaisesRegex(ValueError, "оба события"):
            gear.events(trace(False) + "Spire Light " + body, False, False)

    def test_invalid_facts(self):
        for key, field, value in [
                ("sim", "tick", 374), ("sim", "hash", "short"), ("sim", "module", "tar_m02aa"),
                ("sim", "script_faults", [2]), ("sim", "cap_hits", 1), ("sim", "source", "replay"),
                ("ui", "refusals", ["bad"]), ("scene", "creature_refusals", ["bad"]),
                ("scene", "missing_texture_stand_ins", {"pfbcm01": "fallback"}),
                ("pipelines", "waiting", 1), ("pipelines", "failed", 1), ("fade", "alpha", .2),
                ("rtwp", "mode", None), ("duel", "rules", "ja")]:
            facts = frame("classic", 0)
            facts[key][field] = value
            with self.subTest(field=field), self.assertRaises(ValueError):
                gear.state(facts, "classic")

    def fixture(self, armor=False):
        if not armor:
            self.root = Path(self.enterContext(tempfile.TemporaryDirectory()))
        prefix = "suit" if armor else "demo"
        required = gear.ARMOR if armor else gear.PRIMARY
        body, head = ("pfbcm", "pfhc01") if armor else ("pmbbm", "pmhc04")
        for mode in ("classic", "ja"):
            for index, name in enumerate(PROFILES):
                for variant in (("dev16", "silent16") if index < 2 and not armor else ("dev16",)):
                    folder = self.root / f"{prefix}{mode}{name}-tar_m02ac-{variant}"
                    logs = folder / "home/logs/run"
                    logs.mkdir(parents=True)
                    active = variant == "dev16"
                    meta = dict(mode=mode, detail=gear.DETAIL if active else "off",
                                args=["--profile", name + ".toml", "--stage", "tar_m02ac",
                                      "--body", body, "--head", head])
                    (folder / "run.json").write_text(json.dumps(meta))
                    controls = {"w_vbroshort_001"} if mode == "classic" else {"pfbem"}
                    text = trace(index != 0, required | controls) if active else ""
                    if active and not armor and index == 1:
                        text += trace(True, {"c_drdwar", "pfbcm"})
                    for i in range(2):
                        angle = i * 90 + (5 if mode == "ja" else 0) + (10 if armor else 0)
                        text += (f"INFO console: done: camera 1 2 3 {angle} 0 61 (1 frame)\n"
                                 f"INFO console: done: dump s{i}\nINFO console: done: screenshot face{i}\n")
                        facts = frame(mode, angle)
                        if armor:
                            facts["sim"]["hash"] = ("d" if mode == "classic" else "e") * 64
                        (logs / f"s{i}.json").write_text(json.dumps({"facts": facts}))
                    (logs / "kjk.log").write_text(text + "INFO console: done: screenshot repeat\n")
                    for image in gear.SHOTS:
                        Image.new("RGB", (8, 6), (0, 10, 25)).save(folder / (image + ".png"))
        return self.root / ("suitjathird-tar_m02ac-dev16" if armor else "demojafirst-tar_m02ac-silent16")

    def test_matrix_and_comparisons(self):
        target = self.fixture()
        with redirect_stdout(StringIO()) as output:
            gear.main([str(self.root), "--prefix", "demo", "--profiles", *PROFILES])
        self.assertIn("12", output.getvalue())
        self.assertNotIn(str(self.root), output.getvalue())
        self.assertIn("c_drdwar 1/4", output.getvalue())
        self.assertIn("pfbcm 1/4", output.getvalue())
        self.assertIn("pfbem 0/4", output.getvalue())
        self.assertIn("pfbem 4/4", output.getvalue())
        self.assertIn("w_vbroshort_001 0/4", output.getvalue())
        logs = target / "home/logs/run"
        for path, before, after in [(logs / "s1.json", "b"*64, "c"*64),
                                    (logs / "s0.json", '"fov": 80', '"fov": 85'),
                                    (logs / "kjk.log", "3 95 0", "3 96 0"),
                                    (logs / "kjk.log", "done: screenshot repeat", "start: screenshot repeat"),
                                    (target / "run.json", '"off"', '"people"')]:
            original = path.read_text()
            self.assertIn(before, original)
            path.write_text(original.replace(before, after))
            with self.subTest(field=before), self.assertRaises(ValueError):
                gear.check(self.root, "demo", PROFILES)
            path.write_text(original)
        (target / "repeat.png").unlink()
        with self.assertRaises(ValueError):
            gear.check(self.root, "demo", PROFILES)

    def test_independent_armor_matrix(self):
        self.fixture()
        with self.assertRaises(ValueError):
            gear.check(self.root, "demo", PROFILES, "DEMO")
        target = self.fixture(armor=True)
        with redirect_stdout(StringIO()) as output:
            gear.main([str(self.root), "--prefix", "demo", "--profiles", *PROFILES, "--armor-prefix", "suit"])
        self.assertIn("8 запусков", output.getvalue())
        self.assertIn("замены 4", output.getvalue())
        logs = target / "home/logs/run"
        for path, before, after in [(logs / "s1.json", "e"*64, "b"*64),
                                    (logs / "s0.json", '"fov": 80', '"fov": 85'),
                                    (logs / "kjk.log", "3 105 0", "3 95 0"),
                                    (logs / "kjk.log", "body pfbcm", "body pmbbm"),
                                    (logs / "kjk.log", "detail pfhc01", "detail comm_b_m"),
                                    (target / "run.json", '"pfhc01"', '"pmhc04"'),
                                    (target / "run.json", '"pfbcm"', '"pmbbm"')]:
            original = path.read_text()
            self.assertIn(before, original)
            path.write_text(original.replace(before, after))
            with self.subTest(field=before), self.assertRaisesRegex(ValueError, "suit / ja / third"):
                gear.check(self.root, "demo", PROFILES, "suit")
            path.write_text(original)
        (target / "run.json").unlink()
        with self.assertRaises(ValueError):
            gear.check(self.root, "demo", PROFILES, "suit")


if __name__ == "__main__":
    unittest.main()
