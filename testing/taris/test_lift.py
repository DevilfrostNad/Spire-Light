"""Exercise lift checks without KOTOR or a renderer."""
import json
from pathlib import Path
import tempfile
import unittest

import check_lift as lift


class LiftTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)

    def fixture(self, mode, mapped=False):
        meta = {"script": lift.script(mode), "headless": True, "render_adapter": "fixture"}
        (self.root / "manifest.json").write_text(json.dumps(meta))
        for tick, name in enumerate(("close", "approach", "use", "beyond"), start=1):
            arrived = name == "beyond" or (mode == "ja" and name == "use")
            loading = mode == "ja" and name == "approach"
            rules, active = lift.RULES[mode]
            state = {
                "sim": {"tick": tick, "module": "tar_m03aa" if arrived else "tar_m04aa", "script_faults": []},
                "ui": {"screens": ["loading"] if loading else [], "window": [1280, 720]},
                "duel": {"rules": rules}, "rtwp": {"mode": active},
                "transition": {"kind": "Door", "module": "tar_m03aa"},
                "lifecycle": {"loading_screen": loading, "declined": [], "installing": None,
                              "installs": [{"module": "tar_m03aa", "arrival": "tar03_sw03aaa"}] if arrived else []},
                "pipelines": {"total": 87, "waiting": 0, "failed": 0},
                "scene": {"missing_textures": [] if mapped or arrived else [lift.RESOURCE]},
                "play": {"soles_m": [180.88 if name == "close" else 180.45, 166.53, 1.5]},
            }
            (self.root / (name + ".json")).write_text(json.dumps({"facts": state}))

    def test_map_and_transition(self):
        for mode in lift.RULES:
            self.assertEqual("ui mouse tap left" in lift.script(mode), mode == "classic")
            self.assertNotIn("KeyE", lift.script(mode))
            for mapped in (True, False):
                self.fixture(mode, mapped)
                self.assertEqual(lift.check(self.root, mode, mapped)["map_present"], mapped)
                with self.assertRaisesRegex(ValueError, "lightmap"):
                    lift.check(self.root, mode, not mapped)

    def test_reject_invalid_approach_or_destination(self):
        for name, section, key, wrong in (
            ("close", "transition", "module", "tar_m04aa"),
            ("close", "play", "soles_m", [184, 166, 2]),
            ("approach", "ui", "screens", ["dialogue"]),
            ("approach", "pipelines", "failed", 1),
            ("approach", "play", "soles_m", [184, 166, 2]),
            ("use", "sim", "script_faults", ["fault"]),
            ("beyond", "lifecycle", "installs", []),
            ("beyond", "lifecycle", "loading_screen", True),
            ("beyond", "rtwp", "mode", "other"),
        ):
            self.fixture("ja")
            path = self.root / (name + ".json")
            data = json.loads(path.read_bytes())
            data["facts"][section][key] = wrong
            path.write_text(json.dumps(data))
            with self.assertRaisesRegex(ValueError, name):
                lift.check(self.root, "ja", False)


if __name__ == "__main__":
    unittest.main()
