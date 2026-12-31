"""Synthetic equipment checks. No assets, renderer or Pillow required."""
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import check_equipment as check


def sample(count, focus):
    worn = [list(pair) for pair in check.ITEMS[:count]]
    return {
        "sim": {"module": "tar_m02ac", "script_faults": {}, "tick": 100},
        "ui": {"window": list(check.SIZE), "scale_factor": 1, "focused": focus,
               "screens": ["equip"] if focus else []},
        "duel": {"rules": "advanced"}, "rtwp": {"mode": "kjk.kotor.classic_rtwp"},
        "loot": {"worn": worn, "members": [{"id": 0, "worn": worn}],
                 "party": [tag for _, tag in check.ITEMS[count:]], "feedback": []},
        "pipelines": {"total": 42, "failed": 0, "waiting": 0},
        "armory": {"loading": 0, "holds": {"Seat(0)": [[77, "g_w_blstrrfl001"], None]}},
        "wardrobe": {"loading": [], "wears": ["pfbbl pfhc01"]},
    }


class EquipmentTest(unittest.TestCase):
    def test_row_script_has_no_slot_clicks_or_shortcuts(self):
        row, slot = check.script("row"), check.script("slot")
        for _, _, x, y, _, _, _ in check.CASES:
            self.assertNotIn(f"ui click {x} {y}", row)
            self.assertIn(f"ui pointer {x} {y}", row)
            self.assertIn(f"ui click {x} {y}", slot)
        self.assertNotIn("ui press", row)
        self.assertNotIn("ui double", row)
        self.assertEqual(row.count("ui click 381 "), 6)
        self.assertIn("ui click 381 268", row)
        self.assertEqual(row.count("ui click 201 636"), 2)
        with self.assertRaises(ValueError):
            check.script("invalid")

    def test_panel_requires_both_text_and_background(self):
        blue, red, bg = [(0, 155, 250)], [(180, 22, 0)], [(0, 22, 34)]
        self.assertEqual(check.classify(blue * 1400), "slots")
        self.assertEqual(check.classify(bg * 21000 + blue * 200), "description")
        self.assertEqual(check.classify(bg * 21000 + red * 900), "warning")
        for pixels in ([], bg * 25000, blue * 100, red * 1000):
            with self.assertRaises(ValueError):
                check.classify(pixels)

    def test_reject_bad_inventory_or_wrong_context(self):
        for key, field, value in [
            ("loot", "members", []), ("loot", "party", []), ("loot", "worn", []),
            ("pipelines", "waiting", 1), ("sim", "script_faults", {"test": 1}),
            ("ui", "screens", []), ("ui", "focused", "BTN_BACK"), ("ui", "scale_factor", 1.5),
            ("duel", "rules", "ja"), ("rtwp", "mode", None),
        ]:
            with self.subTest(field=field):
                facts = sample(1, "LB_ITEMS")
                facts[key][field] = value
                with self.assertRaises(ValueError):
                    check.validate(facts, "classic", 1, "LB_ITEMS")

    def test_replay_checks_every_step(self):
        with tempfile.TemporaryDirectory() as root:
            run = Path(root)
            meta = {"script": check.script("row"), "headless": True, "render_adapter": {"name": "test"}}
            (run / "manifest.json").write_text(json.dumps(meta))
            states = {"ready": sample(0, None), "end": sample(3, None)}
            panels = {"opened": "slots"}
            count = 0
            for name, button, _, _, _, action, result in check.CASES:
                states[name + "Start"] = sample(count, "BTN_INV_" + button)
                states[name + "Hover"] = sample(count, "LB_ITEMS")
                states[name + "Card"] = sample(count, "LB_ITEMS")
                panels[name + "Start"] = panels[name + "Hover"] = panels[action] = "slots"
                panels[name + "Card"] = "warning" if name == "left" else "description"
                states[action] = sample(result, "BTN_BACK" if action.startswith("back") else "BTN_EQUIP")
                count = result
            states["refused"]["loot"]["feedback"] = ["refusal"]
            for key, facts in states.items():
                (run / (key + ".json")).write_text(json.dumps({"facts": facts}))
            with patch.object(check, "panel", side_effect=lambda file: panels[file.stem]), patch("builtins.print"):
                check.check(run, "row", "classic")
                with self.assertRaisesRegex(ValueError, "script"):
                    check.check(run, "slot", "classic")
                for tag, wrong in [("bodyCard", "slots"), ("wearHover", "description"), ("leftCard", "description")]:
                    with patch.dict(panels, {tag: wrong}), self.assertRaisesRegex(ValueError, tag):
                        check.check(run, "row", "classic")
                for tag, wrong in [("wearHover", 1), ("oksecond", 2), ("refused", 1)]:
                    path = run / (tag + ".json")
                    saved = path.read_bytes()
                    path.write_text(json.dumps({"facts": sample(wrong, states[tag]["ui"]["focused"])}))
                    with self.assertRaises(ValueError):
                        check.check(run, "row", "classic")
                    path.write_bytes(saved)


if __name__ == "__main__":
    unittest.main()
