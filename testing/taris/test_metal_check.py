import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import metal_check as metal


class PatrolTest(unittest.TestCase):
    def test_shader_pair(self):
        with tempfile.TemporaryDirectory() as work:
            folder = Path(work) / "trial"
            metal.prepare(folder)
            a, b = [(folder / key / metal.SHADER).read_bytes() for key in ("off", "on")]
            self.assertNotEqual(a, b)
            self.assertEqual(a.replace(b"SPIRE_METAL_FILL: bool = false", b"SPIRE_METAL_FILL: bool = true"), b)
            with self.assertRaises(FileExistsError):
                metal.prepare(folder)

    def test_luma(self):
        self.assertEqual(metal.luma([(x, x, x) for x in range(101)]), [50, 80])
        self.assertEqual(metal.luma([(0, 100, 0)] * 10), [71.52, 0])

    def test_patrol(self):
        size = [1280, 720]
        f = dict(sim=dict(tick=375, module="tar_m02ac", script_faults=0, cap_hits=0, hash="a"*64),
                 pipelines=dict(failed=0, waiting=0, total=3), ui=dict(window=size),
                 frame_gen=dict(generated_frames=0), duel=dict(rules="ja"), rtwp=dict(mode=None))
        self.assertEqual(metal.validate(f, size)[0], "ja")
        f["duel"]["rules"], f["rtwp"]["mode"] = "advanced", "kjk.kotor.classic_rtwp"
        self.assertEqual(metal.validate(f, size)[0], "classic")
        for group, key, value in [("sim", "tick", 376), ("sim", "hash", "bad"), ("sim", "cap_hits", 1),
                                  ("duel", "rules", "ja"), ("ui", "window", [960, 540]),
                                  ("pipelines", "waiting", 1), ("frame_gen", "generated_frames", 2)]:
            with self.subTest(key=key), patch.dict(f[group], {key: value}), self.assertRaises(ValueError):
                metal.validate(f, size)

    def test_unmatched_captures(self):
        with patch.object(metal, "read", side_effect=[(("classic",), {}), (("ja",), {})]):
            with self.assertRaisesRegex(ValueError, "Different state"):
                metal.compare(None, None, None, None)


if __name__ == "__main__":
    unittest.main()
