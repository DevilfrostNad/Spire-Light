"""Synthetic tests only. Run locally with Python 3.12 and NumPy."""
import io
from pathlib import Path
import unittest

import numpy as np
import motion_check as m


class FilmTest(unittest.TestCase):
    def trace(self, steps):
        lines = ["t,dt,x,y,z,fx,fy,fz,fov"]
        lines += [f"{i},{dt},{i/10},0,0,0,0,-1,75" for i, dt in enumerate(steps)]
        return io.StringIO("\n".join(lines))

    def test_fixed_clock(self):
        film = [0.0417] * 168
        poses = m.poses(self.trace([0.0417, 0.01, *film, 0.01]))
        self.assertEqual(poses.shape, (168, 7))
        self.assertAlmostEqual(poses[0, 0], 0.2)
        for wrong in (film[:-1], film * 2, film + [0.01] + film, [0.04] * 168):
            self.assertRaises(ValueError, m.poses, self.trace(wrong))

    def test_avoid_false_pairs(self):
        self.assertRaisesRegex(ValueError, "distinct", m.compare, "bay", "half", [Path(".")] * 3)
        p = m.poses(self.trace([0.0417] * 168))
        self.assertRaisesRegex(ValueError, "translation", m.measure, p, [], True)
        p[:, 0] = 0
        self.assertRaisesRegex(ValueError, "travelling", m.measure, p, [], False)

    def test_pixel_centres_and_pan(self):
        a = np.array([0., 0., 0., 0., 0., -1., 75.])
        b = a.copy()
        angle = np.deg2rad(1.0)
        b[3], b[5] = np.sin(angle), -np.cos(angle)
        centre = np.array([639.5, 359.5], dtype=np.float32)
        u, v = m.reproject(a, b, *centre)
        # When the camera turns right, the old centre moves left.
        self.assertAlmostEqual(u, centre[0] - 360 * np.tan(angle) / np.tan(np.deg2rad(37.5)), places=3)
        self.assertAlmostEqual(v, centre[1], places=3)
        np.testing.assert_allclose(m.reproject(b, a, u, v), centre, atol=1e-3)

    def test_bilinear_and_peak(self):
        a = np.array([[0, 2], [6, 8]], dtype=np.float32)
        self.assertAlmostEqual(m.bilinear(a, np.float32(0.25), np.float32(0.5)), 3.5)
        for n in (15, -15):
            self.assertTrue(m.spikes(100, 100+n, 103))
        self.assertFalse(m.spikes(100, 110, 102))
        self.assertFalse(m.spikes(100, 150, 104))
        self.assertFalse(m.spikes(100, 150, 150))
        self.assertAlmostEqual(float(m.luma(np.array([255, 255, 255], dtype=np.uint8))), 255, places=4)
