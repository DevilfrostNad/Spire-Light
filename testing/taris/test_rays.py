"""Synthetic tests for direct K1 beam captures. No game files required."""
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import check_rays as rays
from test_textures import sample


def scene(effect=None, mode="classic"):
    f = sample("start")
    if mode == "classic":
        f["duel"]["rules"], f["rtwp"]["mode"] = "advanced", "kjk.kotor.classic_rtwp"
    f["camera_frame"] = {"view": [0, 0, 0]}
    if effect:
        _, model, texture = effect
        f["script_fx"]["live"] = [dict(model=model, sprays=[[0, [texture], 3]])]
    return f


class BeamChecks(unittest.TestCase):
    def test_schedule(self):
        cmd = rays.commands()
        self.assertEqual(cmd.count("vfx "), 6)
        self.assertEqual(cmd.count("dump "), 19)
        self.assertEqual(cmd.count("screenshot "), 14)
        self.assertIn("vfx 2037 sithpatrol022 0.9 player; tick 765;", cmd)
        self.assertTrue(cmd.endswith("tick 1040; wait 8f; dump z2066; screenshot repeat; quit"))

    def test_live_and_expired(self):
        for mode in ("classic", "ja"):
            for effect in rays.EFFECTS:
                active = scene(effect, mode)
                rays.check_effect(active, mode, 80, effect)
                with self.assertRaises(ValueError):
                    rays.check_effect(active, mode, 80, None)
                active["script_fx"]["live"][0]["sprays"][0][-1] = 0
                rays.check_effect(active, mode, 80, None)
                with self.assertRaises(ValueError):
                    rays.check_effect(active, mode, 80, effect)

    def test_control_requires_lens_ring_without_replacements(self):
        control = rays.EFFECTS[1]
        f = scene(control)
        f["script_fx"]["live"][0]["sprays"].append([0, ["fx_beam03"], 1])
        self.assertRaises(ValueError, rays.check_effect, f, "classic", 80, control)
        self.assertRaises(ValueError, rays.check_effect, scene(rays.EFFECTS[0]), "classic", 80, control)

    def test_capture_mismatch(self):
        self.assertRaises(ValueError, rays.check_effect, scene(), "ja", 80, None)
        self.assertRaises(ValueError, rays.check_effect, scene(), "classic", 81, None)
        with tempfile.TemporaryDirectory() as td:
            paths = [Path(td) / name for name in rays.NAMES]
            self.assertRaises(ValueError, rays.compare, Path(td), [paths[0]] * 3, "classic")
            with patch.object(rays, "read_run", side_effect=[("git", 1), ("git", 2), ("git", 1)]):
                self.assertRaises(ValueError, rays.compare, Path(td), paths, "classic")

    def test_color_boundaries(self):
        try:
            from PIL import Image
        except ImportError:
            self.skipTest("Pillow required for pixel tests")
        im = Image.new("RGB", (6, 1))
        im.putdata([(245, 245, 245), (255, 255, 244), (90, 140, 90), (0, 139, 0),
                    (90, 140, 91), (91, 140, 90)])
        self.assertEqual(rays.colors(im), (1, 1))


if __name__ == "__main__":
    unittest.main()
