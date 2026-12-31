import unittest

from photo_check import PLANS, verify


def capture(profile="native"):
    rows = {}
    tick = 2
    for name, distance in PLANS[profile].items():
        active = distance is not False
        if not active:
            tick += 4
        rows[name] = dict(
            duel=dict(rules="advanced"),
            sim=dict(module="danm14aa", tick=tick, hash="a"*64),
            pipelines=dict(failed=0, waiting=0),
            fsr=dict(state="ready", holds_context=True, failures=0, fallback=None),
            photo=dict(on=active, native_size=profile != "fsr",
                       shot=[[1, 2, 3], [4, 5, 6], 55] if active else None, speed="Stopped",
                       focus_m=distance if active and profile != "fsr" else None))
    return rows


class PhotoTest(unittest.TestCase):
    def test_native_and_limits(self):
        for profile in ("native", "limits", "fsr"):
            rows = capture(profile)
            result = verify(rows, "classic", profile)
            self.assertEqual(len(result["paused_ticks"]), 2 if profile == "limits" else 1)

    def test_mismatch(self):
        for group, key, value in (("sim", "tick", 8), ("sim", "hash", "b"*64),
                                  ("photo", "shot", [1]), ("photo", "focus_m", 1.99),
                                  ("pipelines", "failed", 1), ("pipelines", "waiting", 1),
                                  ("duel", "rules", "ja"), ("sim", "module", "wrong")):
            with self.subTest(key=key), self.assertRaises(ValueError):
                rows = capture()
                rows["focus"][group][key] = value
                verify(rows, "classic", "native")

    def test_fsr_no_fallback_or_lens(self):
        for group, key, value in (("photo", "focus_m", 2), ("fsr", "fallback", "taa"),
                                  ("fsr", "holds_context", False)):
            with self.subTest(key=key), self.assertRaises(ValueError):
                rows = capture("fsr")
                rows["focus"][group][key] = value
                verify(rows, "classic", "fsr")

    def test_movement_binding_wins_over_focus(self):
        rows = capture("remap")
        with self.assertRaisesRegex(ValueError, "translation"):
            verify(rows, "classic", "remap")
        for key in ("moved", "focus"):
            rows[key]["photo"]["shot"][0][1] += 0.7
        verify(rows, "classic", "remap")
        rows["focus"]["photo"]["focus_m"] = 2
        with self.assertRaisesRegex(ValueError, "unexpected lens"):
            verify(rows, "classic", "remap")
        rows["focus"]["photo"]["focus_m"] = None
        rows["old"]["photo"]["on"] = True
        with self.assertRaises(ValueError):
            verify(rows, "classic", "remap")

    def test_reset_after_exit(self):
        for name, key, value in (("near", "focus_m", 0.4), ("far", "focus_m", 33),
                                 ("exit", "focus_m", 32), ("again", "focus_m", 2)):
            with self.subTest(name=name), self.assertRaises(ValueError):
                rows = capture("limits")
                rows[name]["photo"][key] = value
                verify(rows, "classic", "limits")
        rows = capture()
        rows["resumed"]["sim"]["tick"] = rows["entered"]["sim"]["tick"]
        with self.assertRaises(ValueError):
            verify(rows, "classic", "native")
