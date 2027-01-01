"""Exercise the two K1 modes without the games or Pillow."""
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import check_swap as swap
from test_equipment import sample


def fixture(run, mode):
    meta = {"script": swap.SCRIPT, "render_adapter": "test", "headless": True}
    (run / "manifest.json").write_text(json.dumps(meta))
    highlights = {}
    for name in ("ready", "before", "hover", "after", "closed", "reopen", "reset", "end"):
        focus = None
        if name in ("before", "hover", "after"):
            focus = "BTN_EQUIP"
        if name in ("reopen", "reset"):
            focus = "BTN_INV_BODY"
        if mode == "ja" and name in ("hover", "after", "reset"):
            focus = swap.BUTTON
        if focus:
            highlights[name] = 441 if focus == swap.BUTTON else 0
        facts = sample(0 if name == "ready" else 3, focus)
        if mode == "ja":
            facts["duel"]["rules"], facts["rtwp"]["mode"] = swap.RULES["ja"]
            if name in ("after", "closed", "reopen"):
                worn = facts["loot"]["worn"]
                worn[1][1], worn[2][1] = worn[2][1], worn[1][1]
                facts["armory"]["holds"]["Seat(0)"][0] = [5, swap.ITEMS[2][1]]
        (run / (name + ".json")).write_text(json.dumps({"facts": facts}))
    return highlights


class WeaponSwapTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.run_dir = Path(tmp.name)

    def test_hold_across_menu(self):
        run = self.run_dir
        (run / "manifest.json").write_text(json.dumps({
            "script": swap.HOLD_SCRIPT, "render_adapter": "test", "headless": True}))
        self.assertEqual(swap.HOLD_SCRIPT.count("ui keys hold F7"), 3)
        self.assertEqual(swap.HOLD_SCRIPT.count("ui keys up F7"), 3)
        classic = {"mode": "kjk.kotor.classic_rtwp",
                   "me": {"locomotion": "GroundNav", "rig": "OdysseyNative", "hp": 1}}
        ja = {"mode": None, "me": {"locomotion": "JaDefault", "rig": "JaHybrid", "hp": 1}}
        on = 'the combat modes in use changed modes=["kjk.kotor.classic_rtwp"]\n'
        off = 'the combat modes in use changed modes=[]\n'
        for mode, start, other, log in (("ja", ja, classic, on + off),
                                        ("classic", classic, ja, on + off + on)):
            for i, name in enumerate(("ready", "first", "held", "released", "opened", "blocked",
                                      "crossed", "closed", "second", "returned", "end")):
                facts = {"sim": {"tick": i, "module": "tar_m02ac", "source": "live",
                                 "script_faults": [], "cap_hits": 0},
                         "pipelines": {"total": 1, "failed": 0, "waiting": 0},
                         "duel": {"rules": swap.RULES[mode][0]}, "rtwp": other if 1 <= i <= 7 else start,
                         "ui": {"screens": ["options_combat"] if i in (4, 5) else []}}
                (run / (name + ".json")).write_text(json.dumps({"frame": i, "facts": facts}))
            (run / "kjk.log").write_text(log)
            self.assertEqual(swap.check_hold(run, mode)["switches"], 2)
            (run / "kjk.log").write_text(log + off + on)
            with self.assertRaisesRegex(ValueError, "extra combat"):
                swap.check_hold(run, mode)
            (run / "kjk.log").write_text(log)
            crossed = json.loads((run / "crossed.json").read_bytes())
            crossed["facts"]["rtwp"] = start
            (run / "crossed.json").write_text(json.dumps(crossed))
            with self.assertRaisesRegex(ValueError, "crossed: incorrect"):
                swap.check_hold(run, mode)

    def test_normal_routes(self):
        self.assertEqual(swap.SCRIPT.count("ui click 897 547"), 2)
        self.assertNotIn("ui press", swap.SCRIPT)
        for mode in swap.RULES:
            ink = fixture(self.run_dir, mode)
            with patch.object(swap, "yellow", side_effect=lambda path: ink[path.stem]):
                self.assertEqual(swap.check(self.run_dir, mode), ink)
                ink["hover"] = 0 if mode == "ja" else 441
                with self.assertRaisesRegex(ValueError, "hover: .*highlight"):
                    swap.check(self.run_dir, mode)

    def test_change_modes_in_one_session(self):
        ink = fixture(self.run_dir, "ja")
        require_classic = {"switched", "disabled", "blocked"}
        meta = {"script": swap.CYCLE_SCRIPT, "render_adapter": "test", "headless": True}
        (self.run_dir / "manifest.json").write_text(json.dumps(meta))
        self.assertEqual(swap.CYCLE_SCRIPT.count("ui keys tap F7"), 2)
        for name, old in (("switched", "end"), ("disabled", "reopen"), ("blocked", "reopen"),
                          ("returned", "end"), ("enabled", "hover"), ("swapped", "after"),
                          ("finish", "closed")):
            data = json.loads((self.run_dir / (old + ".json")).read_bytes())
            if name in require_classic:
                data["facts"]["rtwp"]["mode"] = swap.RULES["classic"][1]
                data["facts"]["loot"] = sample(3, None)["loot"]
                data["facts"]["armory"] = sample(3, None)["armory"]
            if old in ink:
                ink[name] = ink[old]
            (self.run_dir / (name + ".json")).write_text(json.dumps(data))
        with patch.object(swap, "yellow", side_effect=lambda path: ink[path.stem]):
            self.assertEqual(swap.check(self.run_dir, "ja", True), ink)
            with self.assertRaisesRegex(ValueError, "start the F7"):
                swap.check(self.run_dir, "classic", True)
            ink["disabled"] = 441
            with self.assertRaisesRegex(ValueError, "disabled: .*highlight"):
                swap.check(self.run_dir, "ja", True)
            ink["disabled"] = 0
            (self.run_dir / "returned.json").write_bytes((self.run_dir / "switched.json").read_bytes())
            with self.assertRaisesRegex(ValueError, "returned: combat mode changed"):
                swap.check(self.run_dir, "ja", True)

    def test_classic_focus_regression(self):
        fixture(self.run_dir, "classic")
        file = self.run_dir / "hover.json"
        data = json.loads(file.read_bytes())
        data["facts"]["ui"]["focused"] = swap.BUTTON
        file.write_text(json.dumps(data))
        with patch.object(swap, "yellow", return_value=0):
            with self.assertRaisesRegex(ValueError, "hover: unexpected swap focus"):
                swap.check(self.run_dir, "classic")

    def test_swap_must_persist_until_second_click(self):
        ink = fixture(self.run_dir, "ja")
        with patch.object(swap, "yellow", side_effect=lambda path: ink[path.stem]):
            for name in ("after", "closed", "reopen", "reset", "end"):
                file = self.run_dir / (name + ".json")
                original = file.read_bytes()
                data = json.loads(original)
                facts = data["facts"]
                facts["armory"]["holds"]["Seat(0)"] = [None, None]
                file.write_text(json.dumps(data))
                with self.assertRaisesRegex(ValueError, name + ": incorrect visible weapon"):
                    swap.check(self.run_dir, "ja")
                data = json.loads(original)
                data["facts"]["loot"]["members"][0]["worn"] = []
                file.write_text(json.dumps(data))
                with self.assertRaisesRegex(ValueError, name + ": wrong equipment"):
                    swap.check(self.run_dir, "ja")
                file.write_bytes(original)


if __name__ == "__main__":
    unittest.main()
