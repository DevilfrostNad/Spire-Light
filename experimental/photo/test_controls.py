import unittest

from control_check import DEFAULTS, script, verify


def fixture():
    settings = {"key." + k: v for k, v in DEFAULTS.items()}
    settings.update({"key.left": "BracketLeft", "key.right": "BracketRight", "key.jump": "Enter",
                     "display.msaa": "taa"})
    manifest = dict(headless=True, script=script("both"))
    rows = {}
    for tag in ("before", "entered", "coupled", "nearer", "farther", "capture", "resumed"):
        active = tag not in ("before", "resumed")
        focus = 2 if active and tag != "entered" else None
        hints = ["F: focus off (2.00 m)" if focus else "F: focus", "Esc: leave    Left click: take a screenshot"]
        rows[tag] = dict(sim=dict(module="danm14aa", tick=40 if tag == "resumed" else 10, hash="a"*64),
                         duel=dict(rules="advanced"), pipelines=dict(total=10, waiting=0, failed=0),
                         photo=dict(on=active, focus_m=focus, hints=hints))
    return settings, manifest, rows


class Controls(unittest.TestCase):
    def test_remapped_camera_key(self):
        actions = script("jaremap")
        self.assertIn("ui keys tap F2; wait 1s; dump old; ui keys tap F6", actions)
        self.assertEqual(actions.count("ui keys tap F6"), 2)
        self.assertIn("ui keys tap KeyF BracketRight", actions)

    def test_blocked_keys(self):
        verify("both", *fixture())
        for key, value in (("focus_m", 2.38), ("hints", ["F: focus off (2.00 m) ]: farther", "Left click"]),
                           ("hints", ["F: focus off (2.00 m)", "Enter or left click"]), ("on", False)):
            cfg, manifest, states = fixture()
            states["coupled"]["photo"][key] = value
            with self.assertRaises(ValueError):
                verify("both", cfg, manifest, states)

    def test_wrong_input_or_simulation(self):
        for key, value in (("hash", "b"*64), ("tick", 11), ("module", "other")):
            cfg, manifest, states = fixture()
            states["nearer"]["sim"][key] = value
            with self.assertRaises(ValueError):
                verify("both", cfg, manifest, states)
        cfg, manifest, states = fixture()
        cfg["key.jump"] = "Space"
        with self.assertRaises(ValueError):
            verify("both", cfg, manifest, states)


if __name__ == "__main__":
    unittest.main()
