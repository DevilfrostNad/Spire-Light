"""Synthetic coverage for the K1 dress, exchange and F7 comparison."""
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import check_clips as ck


def facts():
    return dict(sim=dict(tick=625, source="live", script_faults=[], cap_hits=0, hash="a" * 64, module="tar_m02ac"),
                ui=dict(screens=[], refusals=[]), pipelines=dict(total=1, failed=0, waiting=0),
                rtwp=dict(me=dict(rig="OdysseyNative", hp=12), mode="kjk.kotor.classic_rtwp",
                          anim=dict(drawn=[dict(clip="pause1", weight=1)], fading=False, own=None)),
                characters=dict(roster=[dict(id=0, disguised=True, clip={})]),
                made=dict(disguises=[dict(armour="ptar_sitharmor", appearance=28, drawn=True, id=0, loading=False)]),
                loot=dict(worn=[[1, "ptar_sitharmor"]]))


class Clips(unittest.TestCase):
    def test_mask_requires_visible_armour(self):
        f = facts()
        self.assertTrue(ck.pose("mask", 1, f)["disguised"])
        for key, value in (("drawn", False), ("appearance", 9), ("id", 1), ("loading", True)):
            f = facts()
            f["made"]["disguises"][0][key] = value
            with self.assertRaises(ValueError):
                ck.pose("mask", 1, f)

    def test_pair_requires_matching_exchange(self):
        f = facts()
        f["sim"].update(module="tat_m17aa", tick=650)
        f["characters"]["roster"][0]["disguised"] = False
        a = f["rtwp"]["anim"]
        a.update(own=dict(exchange_id=1), target=dict(exchange_id=1))
        a["drawn"].append(dict(clip="c2d1", weight=0.28))
        self.assertEqual(ck.pose("pair", 1, f)["tick"], 650)
        a["target"]["exchange_id"] = 2
        with self.assertRaises(ValueError):
            ck.pose("pair", 1, f)

    def test_switch_needs_active_ja(self):
        f = facts()
        f["characters"]["roster"][0]["disguised"] = False
        with self.assertRaises(ValueError):
            ck.pose("switch", 1, f)
        f["rtwp"]["me"]["rig"] = "JaHybrid"
        f["rtwp"]["mode"] = None
        self.assertFalse(ck.pose("switch", 1, f)["disguised"])
        f["rtwp"]["anim"]["fading"] = True
        with self.assertRaises(ValueError):
            ck.pose("switch", 1, f)

    def test_changed_weight_fails_even_with_identical_simulation(self):
        a = ck.pose("mask", 1, facts())
        b = dict(a, drawn=[dict(clip="pause1", weight=0.7)])
        with tempfile.TemporaryDirectory() as work:
            folder = Path(work)
            with patch.object(ck, "capture", side_effect=[[a], [b]]):
                with self.assertRaisesRegex(ValueError, "drawn"):
                    ck.compare("mask", folder, folder.parent)
            with self.assertRaisesRegex(ValueError, "separate"):
                ck.compare("mask", folder, folder)


if __name__ == "__main__":
    unittest.main()
