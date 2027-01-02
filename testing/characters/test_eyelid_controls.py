"""Synthetic OFF/OFF/ON captures for the PFHC01 dialogue check."""
import contextlib
import io
import json
from pathlib import Path
import tempfile
import unittest

import eyelid_check as lids


class EyelidControls(unittest.TestCase):
    def test_script(self):
        for mode in lids.CAMERA:
            prefix = lids.commands(mode, True).split("tick 4424;")[0]
            expected = prefix + "".join(
                f"tick {tick}; wait 9f; dump d{tick}; screenshot b{tick}; wait 15f; screenshot r{tick}; "
                for tick in (4424, 4435, 4441, 4456)) + "quit"
            with contextlib.redirect_stdout(io.StringIO()) as out:
                lids.main(["--dialogue", "--control", mode])
            self.assertEqual(out.getvalue().strip(), expected)

    def test_cli_rejects_wrong_mode_or_folder_count(self):
        for args in ("--control classic", "--dialogue --control ja OFF ON", "--dialogue ja OFF1 OFF2 ON"):
            with self.subTest(args=args), contextlib.redirect_stderr(io.StringIO()), self.assertRaises(SystemExit) as exc:
                lids.main(args.split())
            self.assertEqual(exc.exception.code, 2)

    def captures(self, mode, control=True):
        try:
            from PIL import Image
        except ImportError:
            self.skipTest("Pillow required for image comparison")
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        paths = [Path(temp.name) / label for label in (("off1", "off2", "on") if control else ("off", "on"))]
        script = lids.commands(mode, True, control)
        trace = "".join(f"Spire Light eyelids pfhc01 clip=pause1 node=eye{side}lid changed=31/32\n"
                        for side in "LR")
        combat, locomotion, rig = lids.MODES[mode]
        facts = dict(sim=dict(module="end_m01aa", hash="a"*64, script_faults=[], cap_hits=0),
                     ui=dict(refusals=[]), pipelines=dict(total=1, failed=0, waiting=0),
                     rtwp=dict(mode=combat, me=dict(locomotion=locomotion, rig=rig)),
                     dialogue=dict(dialog="end_trask01", entry=55, answering=True),
                     characters=dict(roster=[dict(id=0, head_yaw=0, head_pitch=0,
                                                  clip=dict(gait={"pause1": 1.0}, acted=[]))]),
                     lighting=dict(active=3), camera_frame=dict(view=[0, 0, 0]), render_adapter="GPU")
        for index, folder in enumerate(paths):
            folder.mkdir()
            manifest = dict(script=script, headless=True, git="test", mods=[], render_adapter="GPU")
            (folder / "manifest.json").write_text(json.dumps(manifest), encoding="utf-8")
            (folder / "kjk.log").write_text(trace if folder == paths[-1] else "", encoding="utf-8")
            for i, (name, tick) in enumerate((("start", 4110), ("dark", 4125), ("reset", 4126))):
                head = 'Some("pfhc01d1")' if name == "dark" else "None"
                facts["wardrobe"] = dict(loading=[], dressings=i, wears=[f'pfbal pfhc01 {head} Some("pfbal01") None'])
                facts["sim"]["tick"] = tick
                (folder / f"{name}.json").write_text(json.dumps(dict(facts=facts)), encoding="utf-8")
            ticks = lids.CONTROL_TICKS if control else lids.DIALOG_TICKS
            for n, tick in enumerate(ticks, 1):
                facts["sim"]["tick"] = tick
                (folder / f"d{tick}.json").write_text(json.dumps(dict(facts=facts)), encoding="utf-8")
                image = Image.new("RGB", (1280, 720))
                if folder == paths[-1]:
                    image.paste((0, 9, 0), (650, 340, 652, 341))
                    image.putpixel((620, 340), (8, 8, 8))
                elif index == 1:
                    image.paste((9, 0, 0), (609, 340, 609+n, 341))
                image.save(folder / f"b{tick}.png")
                if control or tick == ticks[-1]:
                    image.paste((0, 0, 9), (620, 380, 621+index, 381))
                    image.save(folder / (f"r{tick}.png" if control else "repeat.png"))
        return paths

    def test_pairs_and_repeats(self):
        for mode in lids.CAMERA:
            paths = self.captures(mode)
            with contextlib.redirect_stdout(io.StringIO()) as out:
                lids.main(["--dialogue", "--control", mode, *map(str, paths)])
            report = json.loads(out.getvalue())
            self.assertEqual(report["windows"], ["left", "right", "lower_face"])
            self.assertNotIn("repeat_off_on", report)
            self.assertEqual(report["rgb_delta_gt8"], {
                str(tick): dict(off1_off2=[n, 0, 0], off1_on=[0, 2, 0], off2_on=[n, 2, 0],
                                repeat_off1=[0, 0, 1], repeat_off2=[0, 0, 2], repeat_on=[0, 0, 3])
                for n, tick in enumerate(lids.CONTROL_TICKS, 1)})

    def test_control_gates(self):
        off, other, on = self.captures("ja")
        for args, message in (((off, off, on), "distinct"), ((off, on, other), "Unexpected eyelid trace")):
            with self.subTest(args=args), self.assertRaisesRegex(ValueError, message):
                lids.compare("ja", args[0], args[2], True, off2=args[1])
        for folder, name, section, key, value, message in (
                (other, "manifest", None, "git", "other", "Different capture settings"),
                (other, "reset", "wardrobe", "dressings", 0, "Failed to reset"),
                (other, "d4435", "camera_frame", "view", [1, 2, 3], "Mismatched scene at 4435"),
                (on, "d4441", "lighting", "active", 9, "Mismatched scene at 4441")):
            path = folder / f"{name}.json"
            original = path.read_bytes()
            doc = json.loads(original)
            record = doc if section is None else doc["facts"][section]
            record[key] = value
            path.write_text(json.dumps(doc), encoding="utf-8")
            with self.subTest(name=name), self.assertRaisesRegex(ValueError, message):
                lids.compare("ja", off, on, True, off2=other)
            path.write_bytes(original)

    def test_original_dialogue_report(self):
        off, on = self.captures("classic", control=False)
        report = lids.compare("classic", off, on, dialogue=True)
        self.assertEqual(report["rgb_delta_gt8"], {tick: [0, 2, 0] for tick in lids.DIALOG_TICKS})
        self.assertEqual(report["repeat_off_on"], [[0, 0, 1], [0, 0, 2]])
