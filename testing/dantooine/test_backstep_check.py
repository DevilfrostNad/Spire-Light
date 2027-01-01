"""Synthetic comparisons for backsteps, stopping and negative controls."""
import math
import unittest

import backstep_check as s
from test_boot_check import scan


def rows(trial, mode="ja", plant="on"):
    for row in scan(mode):
        f = row["facts"]
        hero = f["characters"]["roster"][0]
        c = hero["feet"]["contact"]
        c["drawn"] = plant == "on"
        active = trial and c["drawn"] and hero["legs"] == s.BACK
        c.update(spire_step=int(active), spire_rise=[0.009 if active else 0, 0],
                 spire_points=[3, 4] if trial and c["drawn"] else [0, 0])
        for seg in ("before", "after"):
            for part in c[seg]:
                x, y, z = part["ankle"]
                half = (0.88 - z) / 2
                part.update(hip=[x, y, 0.88], knee=[x, y + math.sqrt(0.45**2 - half**2), z + half])
        if hero["legs"] == s.BACK:
            f["spire_boot_contact"]["left"]["drawn"].update(
                min_gap_m=-0.003 if active else -0.012, below_10mm=int(not active))
        yield row


def compare(trial):
    return s.compare(rows(False), trial, "ja", "m", "on", 12)


class Backstep(unittest.TestCase):
    def test_report_lists_control_and_trial_by_leg_and_phase(self):
        report = compare(rows(True))
        self.assertEqual((report["shared_ticks"], report["rigid_points"]), (210, [3, 4]))
        back = report["groups"]["backstep"]
        self.assertEqual(back["targeted"], 71)
        self.assertEqual(back["motion"]["max_target_mm"], 9)
        self.assertEqual(back["drawn"]["measured"], 142)
        self.assertEqual(back["drawn"]["recovered"], 71)
        self.assertEqual(back["drawn"]["trial_deep"], 0)
        self.assertEqual(back["collision"]["recovered"], 0)
        self.assertEqual(report["groups"]["stop"]["targeted"], 0)

    def test_negative_controls(self):
        for mode, plant in (("ja", "collision"), ("classic", "on")):
            report = s.compare(rows(False, mode, plant), rows(True, mode, plant), mode, "m", plant, 16)
            self.assertEqual(report["groups"]["all"]["targeted"], 0)
        baseline = list(rows(True))
        self.assertRaisesRegex(ValueError, "disabled", s.compare, baseline, rows(True), "ja", "m", "on", 12)

    def test_partial_floor_does_not_count_as_recovered(self):
        trial = list(rows(True))
        trial[140]["facts"]["spire_boot_contact"]["left"]["drawn"]["traced"] = 3
        trial[141]["facts"]["spire_boot_contact"]["left"]["drawn"]["min_gap_m"] = 0.02
        info = compare(trial)["groups"]["backstep"]["drawn"]
        self.assertEqual((info["missing"], info["new_high"], info["recovered"]), (1, 1, 69))

    def test_reject_invalid_geometry_or_wrong_window(self):
        for i, key, value in ((4, "spire_step", 0.2), (140, "spire_rise", [0.02, 0]),
                              (120, "spire_rise", [0.002, 0]), (141, "spire_points", [0, 3]),
                              (140, "spire_step", 0), (205, "spire_step", 0.1)):
            with self.subTest(i=i, key=key):
                trial = list(rows(True))
                s.feet(trial[i])["contact"][key] = value
                self.assertRaises(ValueError, compare, trial)
        trial = list(rows(True))
        s.feet(trial[151])["contact"]["after"][1]["knee"][0] += 0.2
        self.assertRaisesRegex(ValueError, "lengths", compare, trial)

    def test_reject_hash_drift_or_unobserved_correction(self):
        trial = list(rows(True))
        trial[130]["facts"]["sim"]["hash"] = "b" * 64
        self.assertRaisesRegex(ValueError, "hashes", compare, trial)
        for row in trial:
            s.feet(row)["contact"]["spire_rise"] = [0, 0]
        self.assertRaisesRegex(ValueError, "never engaged", compare, trial)


if __name__ == "__main__":
    unittest.main()
