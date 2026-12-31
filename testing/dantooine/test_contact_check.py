"""Synthetic contact traces with known displacements, no captured game data."""
import copy
import unittest

import contact_check as c
from test_stride_check import walk


def sample(x, z):
    return {"sole": [[x, y, z] for y in (-0.12, 0, 0.12)], "floor": [0.0] * 3, "ankle": [x, 0, z + 0.08]}


def measured(mode='classic'):
    for i, row in enumerate(walk(mode)):
        feet = c.feet(row)
        feet["moved"][1] = 0.073 if 117 <= i < 125 else 0.003
        base = -feet["moved"][1]
        feet["contact"] = dict(ground=base, root_z=base - 0.01, drawn=True,
                               before=[sample(0, -0.003), sample(0.2, base)],
                               after=[sample(0, 0), sample(0.2, 0)])
        yield row


class Contact(unittest.TestCase):
    def test_sudden_root_drop(self):
        report = c.evaluate(walk(), measured(), "classic", "m", "on")
        self.assertEqual(report["shared_ticks"], 210)
        peak = report["peak"]
        self.assertEqual(peak["ground_dz_mm"], -70)
        self.assertEqual(peak["root_dz_mm"], -70)
        self.assertEqual(peak["before"]["ankle_dz_mm"], -70)
        self.assertEqual(peak["after"]["ankle_dz_mm"], 0)
        self.assertEqual(peak["before"]["min_gaps_mm"], [-3, -73])
        self.assertEqual(report["before"]["feet_below_10mm"], 8)
        self.assertEqual(report["after"]["feet_below_10mm"], 0)

    def test_horizontal_drift_excludes_motion(self):
        rows = list(measured())
        for i, x in [(30, 2), (-1, 0.007)]:
            p = c.feet(rows[i])["contact"]
            p["before"][0] = sample(x, -0.003)
            p["after"][0] = sample(x, 0)
        report = c.evaluate(walk(), rows, "classic", "m", "on")
        self.assertEqual(report["after"]["stop_max_xy_step_mm"], 7)

    def test_ja_settling_requires_a_continuous_hold(self):
        rows = list(measured("ja"))
        for i in range(len(rows), c.HOLD):
            row = copy.deepcopy(rows[-1])
            row["frame"] = 30 + i
            tick = 377 + i * 125 // 60
            row["facts"]["sim"].update(tick=tick, hash=f"{tick:064x}")
            rows.append(row)
        for i, x in [(201, 0.042), (241, 0.0005)]:
            p = c.feet(rows[i])["contact"]
            p["before"][0] = sample(x, -0.003)
            p["after"][0] = sample(x, 0)
        report = c.settle(walk("ja"), rows, "m")
        self.assertEqual(report["stop_max_xy_step_mm"], 42)
        self.assertEqual(report["settled_max_xy_step_mm"], 0.5)
        with self.assertRaisesRegex(ValueError, "320"):
            c.settle(walk("ja"), rows[:-1], "m")
        rows[-1]["frame"] += 1
        with self.assertRaisesRegex(ValueError, "cadence"):
            c.settle(walk("ja"), rows, "m")

    def test_no_invented_floor_or_malformed_sole(self):
        for key, value in (("floor", [0, None, 0]), ("floor", [0, 0, False]),
                           ("ankle", [0, 0, float("inf")]), ("sole", [[0, 0, 0]] * 3)):
            s = sample(0, 0)
            s[key] = value
            with self.assertRaises(ValueError):
                c.check_sample(s)

    def test_surface_and_correction(self):
        f = c.feet(next(measured()))
        with self.assertRaisesRegex(ValueError, "surface"):
            c.read_contact(f, "collision")
        f["moved"][0] += 0.002
        with self.assertRaisesRegex(ValueError, "distance"):
            c.read_contact(f, "on")

    def test_independent_control(self):
        with self.assertRaisesRegex(ValueError, "control"):
            c.evaluate(measured(), measured(), "classic", "m", "on")
        rows = list(measured())
        rows[70]["facts"]["sim"]["hash"] = "f" * 64
        with self.assertRaisesRegex(ValueError, "Simulation"):
            c.evaluate(walk(), rows, "classic", "m", "on")


if __name__ == "__main__":
    unittest.main()
