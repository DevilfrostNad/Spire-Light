"""Numerical tests for the generated technical maps. Run before packing."""
from pathlib import Path
import unittest
import numpy as np


def data(stem, variant="full"):
    raw = (Path("work") / variant / "override" / f"lhr_{stem}.tga").read_bytes()
    size = int.from_bytes(raw[12:14], 'little')
    return np.frombuffer(raw, np.uint8, offset=18).reshape(size, size, 4)[:, :, [2, 1, 0, 3]]


def reduce2(a):
    s = a.shape[0] // 2
    return a.reshape(s, 2, s, 2, *a.shape[2:]).mean(axis=(1, 3))


class Materials(unittest.TestCase):
    def test_instrument_masks(self):
        for variant in ["full", "lite"]:
            masks = set()
            for i in range(1, 4):
                rgb = data(f"panl0{i}_e", variant)[:, :, :3]
                q = len(rgb) // 4
                self.assertEqual(rgb[q:-q, q:-q].max(), 0)
                on = np.any(rgb, axis=-1)
                self.assertTrue(.20 < on.mean() < .39, (variant, i, on.mean()))
                self.assertEqual(on[[0,-1], :].sum() + on[:, [0,-1]].sum(), 0)
                masks.add(on.tobytes())
            self.assertEqual(len(masks), 3)

    def test_exposed_guides_and_painted_centres(self):
        for variant in ["full", "lite"]:
            for name in ['dor01', 'dor02']:
                rm = data(name + '_rm', variant) / 255.
                q = len(rm) // 4
                metal = rm[:, :, 1] > .60
                self.assertTrue(.08 < metal.mean() < .15)
                self.assertLess(rm[q:-q, q:-q, 1].mean(), .08)
                self.assertLess(rm[metal, 0].mean(), rm[q:-q, q:-q, 0].mean())
                if variant == "full":
                    self.assertGreater(rm[metal, 3].mean(), .95)
            self.assertFalse(np.array_equal(data('dor01_n', variant), data('dor02_n', variant)))

    def test_grooves_stop_at_the_mask(self):
        # The lhr_flr01 inset is clipped near the end of the traction route.
        # Regression: 0.1.0 etched its roughness/coat into the end even when
        # the height and cavity multipliers were zero.
        rm = data('flr01_rm')[:, :, 3] / 255.
        x = int(.247 * len(rm))
        self.assertLess(rm[110:154, x].mean(), .75)
        self.assertGreater(rm[340:476, x].mean(), .95)
        tech = data('tech01_rm')[:, :, 0] / 255.
        outside = tech[:, 210:300]
        centres = np.arange(5, 15) * 512 / 20
        groove = outside[centres.astype(int)].mean()
        gap = outside[(centres+12).astype(int)].mean()
        self.assertLess(abs(groove - gap), .035)

    def test_linear_light_filter(self):
        for key in ['panl01', 'panl02', 'panl03', 'lit01', 'lit02']:
            a = data(key+'_e')[:, :, :3] / 255.
            b = data(key+'_e', 'lite')[:, :, :3] / 255.
            expected = reduce2(a**2.2)**(1/2.2)
            self.assertLessEqual(np.abs(b-expected).max(), .501/255)

    def test_roughness_and_normals_across_scales(self):
        for key in ['flr01','flr02','dor01','dor02','tech01']:
            n = data(key+'_n')[:, :, :3].astype('f') / 127.5 - 1
            r = data(key+'_rm')[:, :, 0].astype('f') / 255
            n_lite = data(key+'_n','lite')[:, :, :3] / 127.5 - 1
            r_lite = data(key+'_rm','lite')[:, :, 0] / 255
            normal = reduce2(n)
            normal /= np.linalg.norm(normal, axis=-1, keepdims=True)
            self.assertLess(np.abs(normal - n_lite).max(), .0041)
            mean = reduce2(n / np.linalg.norm(n, axis=-1, keepdims=True))
            spread = np.maximum(0, 1-(mean**2).sum(axis=-1))
            rms = np.sqrt(reduce2(r*r))
            expected = np.minimum(.89, np.sqrt(rms*rms + np.minimum(.045, .28*spread)))
            self.assertLessEqual(np.abs(r_lite-expected).max(), .502/255)
            self.assertGreater(np.count_nonzero(r_lite-rms > .007), 10)

    def test_height_orientation(self):
        for key in ['flr01','flr02']:
            h = data(key+'_h')[:, :, 0].astype('f')
            n = data(key+'_n')[:, :, :2].astype('f') / 127.5 - 1
            for channel, axis in enumerate([1, 0]):
                delta = np.roll(h,1,axis=axis)-np.roll(h,-1,axis=axis)
                prominent = np.abs(delta) > 5
                self.assertGreater(prominent.sum(), 1000)
                self.assertTrue((n[:, :, channel][prominent]*delta[prominent] > 0).all())


if __name__ == "__main__":
    unittest.main(verbosity=2)
