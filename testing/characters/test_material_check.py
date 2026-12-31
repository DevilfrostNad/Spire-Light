"""Exercise the state and material gates with synthetic records only."""
import unittest
from unittest.mock import patch

import material_check as m


class MaterialCheck(unittest.TestCase):
    def test_require_held_head(self):
        actor = dict(id=4, head_yaw=0, head_pitch=0, legs_yaw=90, soles_m=[0, 0, 1],
                     legs="stand", torso="stand", view=[0, 90, 0])
        facts = {"dialogue": {"mouth": {"speaker": 4}}, "characters": {"roster": [actor]}}
        self.assertEqual(m.pose(facts)[2], 90)
        for key, bad in (("head_yaw", 0.7), ("head_pitch", False), ("soles_m", [0, None, 1])):
            with self.subTest(key=key), patch.dict(actor, {key: bad}):
                self.assertRaises(ValueError, m.pose, facts)

    def test_match_subject(self):
        rows = ("Spire Light portrait n_traskh/eyes material=eyes\n"
                "Spire Light portrait p_carthh/fringe material=hair\n"
                "Spire Light portrait N_TraskH/face material=skin\n")
        self.assertEqual(m.materials(rows, "trask", True), ["eyes", "skin"])
        self.assertRaises(ValueError, m.materials, rows, "carth", True)
        self.assertRaises(ValueError, m.materials, rows, "trask", False)
        self.assertEqual(m.materials("", "trask", False), [])

    def test_mask_requires_same_subject_and_no_skin_fallback(self):
        eyes = "Spire Light portrait n_traskh/eyera material=eyes\n"
        mask = "Spire Light portrait N_TraskH/head material=mask\n"
        skin = "Spire Light portrait N_TraskH/head material=skin\n"
        self.assertEqual(m.materials(eyes + mask, "trask", True, True), ["eyes", "mask"])
        for rows in (eyes, mask, eyes + skin, eyes + mask + skin, eyes + mask.replace("N_TraskH", "P_CarthH")):
            with self.subTest(rows=rows), self.assertRaises(ValueError):
                m.materials(rows, "trask", True, True)
        self.assertRaises(ValueError, m.materials, eyes + mask, "trask", True)

    def test_pair_modes_before_loading_images(self):
        for pair, states in {"portraits": [(False, False), (True, False)],
                             "mask": [(True, False), (True, True)],
                             "masks": [(True, True), (True, True)]}.items():
            with self.subTest(pair=pair), patch.object(m, "capture", side_effect=[(1, []), (2, [])]) as captures:
                self.assertRaisesRegex(ValueError, "Unmatched", m.measure, "trask", "ja", None, None, pair)
                self.assertEqual([call.args[-2:] for call in captures.call_args_list], states)
        self.assertRaisesRegex(ValueError, "Unknown", m.measure, "trask", "ja", None, None, "skip")

    def test_mismatch_before_loading_images(self):
        with patch.object(m, "capture", side_effect=[(("hash", 90), []), (("hash", 91), ["skin", "eyes"])]):
            self.assertRaisesRegex(ValueError, "Unmatched", m.measure, "carth", "classic", None, None)

    def test_strict_rgb_thresholds(self):
        try:
            from PIL import Image
        except ImportError:
            self.skipTest("Pillow required for image comparison")
        a = Image.new("RGB", (4, 1))
        b = a.copy()
        b.putdata([(1, 0, 0), (0, 2, 0), (0, 0, 8), (9, 9, 9)])
        self.assertEqual(m.count(a, b, (0, 0, 4, 1)), 1)
        self.assertEqual(m.count(a, b, (0, 0, 4, 1), 1), 3)
        self.assertEqual(m.count(a, b, (0, 0, 3, 1)), 0)

    def test_bounds(self):
        self.assertEqual(m.REGIONS.keys(), m.SHOTS.keys())
        self.assertEqual(m.HEADS.keys(), m.SHOTS.keys())
        for regions in m.REGIONS.values():
            self.assertEqual(len(regions), 3)
            for x, y, right, bottom in regions:
                self.assertTrue(0 <= x < right <= 1280 and 150 <= y < bottom <= 568)


if __name__ == "__main__":
    unittest.main()
