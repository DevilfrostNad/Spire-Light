"""Synthetic tests for the optional, single-surface K1 lighting trial."""
from io import BytesIO
from pathlib import Path
import tempfile
import tomllib
import unittest
import zipfile

import passage


class PassageTests(unittest.TestCase):
    def test_exact_pack(self):
        for level, bgr in (("dim", (20, 16, 16)), ("mid", (40, 32, 32))):
            data = passage.archive(level)
            self.assertEqual(data, passage.archive(level))
            with zipfile.ZipFile(BytesIO(data)) as z:
                self.assertEqual(z.namelist(), ["mod.toml", "Override/m04aa_04a_a0002i.tga"])
                manifest = tomllib.loads(z.read("mod.toml").decode())
                self.assertEqual(manifest["mod"]["id"], "sl-taris-passage")
                self.assertEqual(manifest["mod"]["tier"], 1)
                self.assertEqual(manifest["mod"]["game"], "k1")
                self.assertEqual(manifest["capabilities"], {"assets": True})
                self.assertEqual(z.read(z.namelist()[1]), bytes([0, 0, 2] + [0] * 9 +
                                   [4, 0, 4, 0, 24, 0]) + bytes(bgr) * 16)

    def test_new_file_only(self):
        with tempfile.TemporaryDirectory() as tmp:
            out = Path(tmp) / "trial.zip"
            self.assertRaises(ValueError, passage.save, out.with_suffix(".tga"), "mid")
            self.assertRaises(KeyError, passage.save, out, "other")
            self.assertFalse(out.exists())
            passage.save(out, "dim")
            self.assertRaises(FileExistsError, passage.save, out, "mid")
            self.assertEqual(out.read_bytes(), passage.archive("dim"))


if __name__ == "__main__":
    unittest.main()
