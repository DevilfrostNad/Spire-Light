"""Synthetic fixtures only. No local captures are needed."""
import json
from pathlib import Path
import tempfile
import unittest

import stride_check as sc


def walk(mode="classic", body="m", plant="on"):
    combat, locomotion, rig = sc.MODES[mode]
    back, duration = ("BOTH_WALKBACK1", 71) if mode == "ja" else ("BOTH_WALK1", 60)
    legs = (["BOTH_STAND1"] + ["BOTH_WALK1"] * 60 + ["BOTH_RUN1"] * 60
            + [back] * duration + ["BOTH_STAND1"] * (89 - duration))
    for i, pose in enumerate(legs):
        tick = 377 + i * 125 // 60
        feet = {"moved": [0.003, 0.073 if i == 117 else 0.003], "drop": 0.01,
                "tilts": [1.2, 1.4], "offsets": [-0.01, 0.01]}
        player = {"id": 0, "who": "player 0", "alive": True, "legs": pose,
                  "feet": None if plant == "off" else feet}
        yield {"frame": 30 + i, "facts": {
            "sim": {"tick": tick, "hash": f"{tick:064x}", "module": "danm14aa"},
            "scene": {"name": f"play {sc.BODIES[body]} in danm14aa"},
            "rtwp": {"mode": combat, "me": {"locomotion": locomotion, "rig": rig}},
            "pipelines": {"total": 12, "waiting": 0, "failed": 0},
            "characters": {"roster": [player]}}}


def check(rows):
    return sc.check_run(rows, "classic", "m", "on")


class Stride(unittest.TestCase):
    def test_units_and_peak(self):
        ticks, r = check(walk())
        self.assertEqual(len(ticks), 210)
        self.assertEqual((r["max_change_mm"], r["max_ankle_mm"], r["median_ankle_mm"]), (70, 73, 3))
        self.assertEqual(r["peak_leg"], "right")
        self.assertEqual(r["peak_ticks"], list(ticks)[116:118])
        self.assertEqual(r["max_drop_mm"], 10)

    def test_action_and_disabled(self):
        _, r = sc.check_run(walk("ja", "f", "off"), "ja", "f", "off")
        self.assertEqual(r["legs"]["BOTH_WALKBACK1"], 71)
        self.assertNotIn("max_ankle_mm", r)
        with self.assertRaises(ValueError):
            sc.check_run(walk(), "classic", "m", "off")
        with self.assertRaises(ValueError):
            check(walk(plant="off"))

    def test_gaps_and_drift(self):
        rows = list(walk())
        for part in (rows[:-1], rows[:32] + rows[33:], rows[:45] + rows[44:]):
            with self.assertRaises(ValueError):
                check(part)
        for i, row in enumerate(rows):
            row["facts"]["sim"]["tick"] = 377 + i * 2
        with self.assertRaisesRegex(ValueError, "drift"):
            check(rows)

    def test_repeated_sim_tick(self):
        rows = list(walk())
        rows[83]["facts"]["sim"] = rows[82]["facts"]["sim"]
        with self.assertRaisesRegex(ValueError, "cadence"):
            check(rows)

    def test_bad_character_and_pipeline(self):
        for key, value in (("alive", False), ("legs", "BOTH_WALKBACK1"), ("id", 1)):
            rows = list(walk())
            rows[150]["facts"]["characters"]["roster"][0][key] = value
            with self.assertRaises(ValueError):
                check(rows)
        rows = list(walk())
        rows[30]["facts"]["pipelines"]["failed"] = 1
        with self.assertRaises(ValueError):
            check(rows)

    def test_bad_measurements(self):
        for key, value in (("tilts", [0, 31]), ("moved", [-1, 0]), ("moved", [0, True]),
                           ("drop", float("nan")), ("drop", 0.3), ("offsets", [0])):
            rows = list(walk())
            rows[35]["facts"]["characters"]["roster"][0]["feet"][key] = value
            with self.assertRaises(ValueError):
                check(rows)

    def test_compare_on_intersection(self):
        runs = {name: check(walk()) for name in sc.PLANTS}
        runs["off"][0].pop(377)
        runs["off"][0][379] = "f" * 64
        result = sc.compare(runs)
        self.assertEqual(result["on-off"], {"shared_ticks": 209, "hash_mismatches": 1})
        self.assertEqual(result["on-collision"]["hash_mismatches"], 0)
        runs["off"][0].clear()
        with self.assertRaises(ValueError):
            sc.compare(runs)

    def test_close_cameras_do_not_change_timing_or_accept_wrong_views(self):
        with tempfile.TemporaryDirectory() as d:
            folder = Path(d)
            (folder / "m000.json").write_text("{}", encoding="utf-8")
            for camera in ("backstep", "stop"):
                recipe = sc.commands(frames=1, camera=camera)
                self.assertEqual(recipe.replace(sc.CAMERAS[camera], sc.CAMERAS["wide"]),
                                 sc.commands(frames=1))
                manifest = dict(headless=True, script=recipe)
                (folder / "manifest.json").write_text(json.dumps(manifest), encoding="utf-8")
                self.assertEqual(list(sc.snapshots(folder, frames=1, camera=camera)), [{}])
                for other in sc.CAMERAS.keys() - {camera}:
                    with self.assertRaisesRegex(ValueError, "capture recipe"):
                        list(sc.snapshots(folder, frames=1, camera=other))

    def test_script_and_manifest(self):
        self.assertEqual(sc.commands().count("dump m"), 210)
        self.assertIn("dump m209; cut; dump finish; quit", sc.commands())
        with tempfile.TemporaryDirectory() as d:
            folder = Path(d)
            (folder / "manifest.json").write_text(json.dumps({"headless": True, "script": "quit"}))
            with self.assertRaisesRegex(ValueError, "recipe"):
                next(sc.snapshots(folder))


if __name__ == "__main__":
    unittest.main()
