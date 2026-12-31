"""Synthetic rigid pieces for the Taris droid measurements."""
from copy import deepcopy
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import droid_feet as feet


def facts():
    piece = dict(pivot_m=[0, 0, 0.1], centre_m=[0, 0, 0.05],
                 low_m=[0, 0, 0.03], floor_m=0.0)
    droid = dict(id=9, model="l_drdprot", vertices=250,
                 left=deepcopy(piece), right=deepcopy(piece),
                 left_extra=deepcopy(piece), right_extra=deepcopy(piece))
    droid["right_extra"]["low_m"][2] = -0.02
    actor = dict(id=9, who="tar02_droidprot", soles_m=[0, 0, 0], legs_yaw=184)
    return dict(characters=dict(roster=[actor]), droid_feet=[droid], play=dict(render_ms=1000))


class Feet(unittest.TestCase):
    def test_validate_actor_model_and_floor(self):
        for mutation in (
                lambda d: d.update(model="c_drdprot"), lambda d: d.update(id=14),
                lambda d: d.update(vertices=True), lambda d: d.update(left_extra=None),
                lambda d: d["right"].update(floor_m=None),
                lambda d: d["left"].update(low_m=[0, 0, float("nan")]),
                lambda d: d["left_extra"].update(centre_m=[4, 3, 0])):
            row = facts()
            mutation(row["droid_feet"][0])
            with self.assertRaises(ValueError):
                feet.sample(row)
        row = facts()
        row["droid_feet"].append(deepcopy(row["droid_feet"][0]))
        with self.assertRaises(ValueError):
            feet.sample(row)

    def test_drawn_floor_is_distinct_from_collision(self):
        row = facts()
        with self.assertRaisesRegex(ValueError, "drawn floor"):
            feet.sample(row, surface="drawn")
        d = row["droid_feet"][0]
        for k in ("left", "right", "left_extra", "right_extra"):
            d[k]["drawn_m"] = 0.01
        foot = feet.sample(row, surface="drawn")["feet"]["right_extra"]
        self.assertAlmostEqual(foot["gap"], -30)
        self.assertAlmostEqual(foot["floor_delta_mm"], 10)
        self.assertAlmostEqual(feet.sample(row)["feet"]["right_extra"]["gap"], -20)
        for value in (True, None, float("nan"), -3.0):
            d["left"]["drawn_m"] = value
            with self.assertRaises(ValueError):
                feet.sample(row, surface="drawn")

    def test_require_applied_lift_and_two_untouched_controls(self):
        row = facts()
        probes = row["droid_feet"]
        probes[0]["lift_m"] = 0.012000001
        probes.extend(dict(id=i, model="c_drdprot", lift_m=0.0) for i in (3, 14))
        feet.sample(row, lift_mm=12)
        for choice in (8, 0, 10, True):
            with self.assertRaises(ValueError):
                feet.sample(row, lift_mm=choice)
        for value in (0.008, None, False):
            probes[-1]["lift_m"] = value
            with self.assertRaisesRegex(ValueError, "droid 14"):
                feet.sample(row, lift_mm=12)
        probes.pop()
        with self.assertRaisesRegex(ValueError, "control"):
            feet.sample(row, lift_mm=12)

    def test_support_uses_lower_foot_and_strict_band(self):
        contact = feet.sample(facts())
        raised = deepcopy(contact)
        raised["feet"]["right_extra"]["gap"] = 25
        self.assertEqual(feet.support([contact, raised], 20),
                         dict(samples=2, lowest_mm=[-20, 25], penetration=0, airborne=1,
                              mean_abs_mm=22.5))
        contact["feet"]["left"]["gap"] = -30
        result = feet.support([contact], 20)
        self.assertEqual(result["penetration"], 1)
        self.assertEqual(result["airborne"], 0)

    def test_track_fixed_points_only(self):
        first = feet.sample(facts())
        second = deepcopy(first)
        second["time"] += 17
        extra = second["feet"]["right_extra"]
        extra["centre"][0] += 0.005
        second["feet"]["right"]["pivot"][1] -= 0.003
        second["feet"]["right"]["centre"][1] += 0.004
        right = feet.side_stats([first, second], "right", 20)
        self.assertEqual(right["gap_mm"], [-20, -20])
        self.assertEqual(right["primary_mm"], [30, 30])
        self.assertEqual(right["near_pairs"], 1)
        self.assertEqual(right["peak_xy_pivot_mm"], 3)
        self.assertEqual(right["peak_xy_centre_mm"], 4)
        self.assertEqual(right["peak_xy_extra_mm"], 5)
        self.assertIsNone(feet.side_stats([first, second], "left", 20)["peak_xy_pivot_mm"])
        self.assertIsNone(feet.side_stats([first, second], "right", 19)["peak_xy_pivot_mm"])
        second["time"] = first["time"]
        self.assertEqual(feet.side_stats([first, second], "right", 20)["near_pairs"], 0)

    def test_both_pieces_must_be_accounted_for(self):
        a = facts()
        d = a["droid_feet"][0]
        d["left"]["floor_m"] = 0.06
        d["right_extra"]["low_m"][0] = 0.12
        obs = feet.sample(a)
        self.assertEqual(feet.side_stats([obs], "left", 20)["below"], 1)
        # A different corner reaches the floor. No actual centre moved.
        obs["time"] += 20
        shifts = feet.side_stats([feet.sample(facts()), obs], "right", 20)
        self.assertEqual(shifts["peak_xy_extra_mm"], 0)

    def test_require_change_on_the_patrol(self):
        with tempfile.TemporaryDirectory() as tmp, patch.object(feet.turn, "capture"), patch.object(feet.turn, "compare"):
            paths = {k: Path(tmp, k) for k in ("base1", "detail1", "detail2", "base2")}
            for key, path in paths.items():
                path.mkdir()
                (path / "turn.rgb").write_bytes(b"fixture")
                (path / "kjk.log").write_text("Spire Light detail c_drdprot kind=Droid added=347")
            with patch.object(feet, "profile", return_value={"vertices": 250}), \
                    patch.object(feet, "sample"), patch.object(Path, "read_bytes", return_value=b'{"facts":{}}'):
                with self.assertRaisesRegex(ValueError, "patrol itself"):
                    feet.compare(paths, 20)
            # All four recordings contain independent synthetic states.
            for key, path in paths.items():
                a = facts()
                if key.startswith("detail"):
                    a["droid_feet"][0]["vertices"] += 97
                for i in range(66):
                    a["play"]["render_ms"] = i * 16
                    a["characters"]["roster"][0]["legs_yaw"] = 184 if i < 30 else (250 if i < 39 else 359)
                    (path / f"m{i:03}.json").write_text(json.dumps({"facts": a}))
            with self.assertRaisesRegex(ValueError, "detail log"):
                feet.compare(paths, 20)
            for key in ("detail1", "detail2"):
                (paths[key] / "kjk.log").write_text("Spire Light detail l_drdprot kind=Droid added=97")
            self.assertEqual(feet.compare(paths, 20)["added"], 97)

    def test_order_and_mesh_guard(self):
        rows = []
        for i in range(66):
            a = facts()
            a["play"]["render_ms"] = i * 16
            a["characters"]["roster"][0]["legs_yaw"] = 184 if i < 30 else (250 if i < 39 else 359)
            rows.append(feet.sample(a))
        self.assertEqual(feet.profile(rows, 20)["phases"]["turn"]["left"]["above"], 9)
        for key, val in (("phase", "walk"), ("time", 0), ("vertices", 12)):
            bad = deepcopy(rows)
            bad[35][key] = val
            with self.assertRaises(ValueError):
                feet.profile(bad, 20)
        for bad in (0, -1, float("inf"), 101, True):
            with self.assertRaises(ValueError):
                feet.profile(rows, bad)


if __name__ == "__main__":
    unittest.main()
