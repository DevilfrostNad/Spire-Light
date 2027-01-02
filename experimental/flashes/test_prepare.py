"""Synthetic source and numerical checks. These tests do not compile WESL or launch KJK."""
from contextlib import redirect_stdout
from hashlib import sha256
from io import StringIO
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import prepare


def soften(rgb, trans=(1, 1, 1)):
    """Scalar reference for the pinned WESL fragment."""
    if trans != (1, 1, 1) or not all(0 <= c <= 65504 for c in rgb):
        return rgb
    peak = max(rgb)
    if peak <= 0.45:
        return rgb
    excess = peak - 0.45
    scale = (0.45 + 0.55 * excess / (0.55 + excess)) / peak
    return tuple(c * scale for c in rgb)


class Prepare(unittest.TestCase):
    def setUp(self):
        tmp = Path(self.enterContext(tempfile.TemporaryDirectory())).resolve()
        self.out, self.kjk = tmp / "shots", tmp / "source"
        self.shader = self.kjk / "crates/game_render/src" / prepare.LIGHTING
        self.shader.parent.mkdir(parents=True)
        self.fixture = b"fn legacy_over(example) { return combine(background + accum, trans); }\n"
        self.shader.write_bytes(self.fixture.replace(b"\n", b"\r\n"))
        self.enterContext(patch.object(prepare, "SOURCE_SHA", sha256(self.fixture).hexdigest()))
        fragment = prepare.checked(prepare.SHADING / "soften.inc.wesl", prepare.FRAGMENT_SHA)
        expected = self.fixture.replace(b"+ accum,", b"+ spire_soft_flash(accum, trans),") + b"\n" + fragment
        self.enterContext(patch.object(prepare, "SOFT_SHA", sha256(expected).hexdigest()))

    def test_control_soft_probe(self):
        argv = ["--kjk", str(self.kjk), "--guard"]
        with redirect_stdout(StringIO()) as dry:
            prepare.main(argv + ["--check"])
        self.assertFalse(self.out.exists())
        with redirect_stdout(StringIO()) as written:
            prepare.main(argv + ["--out", str(self.out)])
        self.assertEqual(dry.getvalue(), written.getvalue())
        self.assertNotIn(str(self.kjk), written.getvalue())
        files = {}
        for variant in ("control", "soft", "probe"):
            directory = self.out / variant
            self.assertEqual({p.name for p in directory.iterdir()}, {prepare.LIGHTING, prepare.GUARD})
            prepare.checked(directory / prepare.GUARD, prepare.GUARD_SHA)
            files[variant] = (directory / prepare.LIGHTING).read_bytes()
            self.assertIn(sha256(files[variant]).hexdigest(), written.getvalue())
        self.assertEqual(files["control"], self.fixture)
        self.assertEqual(files["probe"], self.fixture.replace(b"+ accum,", b"+ 0.25 * accum,"))
        fragment = prepare.checked(prepare.SHADING / "soften.inc.wesl", prepare.FRAGMENT_SHA)
        self.assertEqual(files["soft"], self.fixture.replace(b"+ accum,", b"+ spire_soft_flash(accum, trans),")
                         + b"\n" + fragment)

    def test_invalid_source_or_guard_fails_before_output(self):
        for key in ("SOURCE_SHA", "FRAGMENT_SHA", "GUARD_SHA", "SOFT_SHA"):
            with self.subTest(key=key), patch.object(prepare, key, "0"*64), self.assertRaises(ValueError):
                prepare.prepare(self.kjk, True, self.out)
            self.assertFalse(self.out.exists())
        with patch.object(prepare, "SOURCE_SHA", sha256(self.fixture * 2).hexdigest()):
            self.shader.write_bytes(self.fixture * 2)
            with self.assertRaises(ValueError):
                prepare.prepare(self.kjk, False, self.out)
        self.assertFalse(self.out.exists())

    def test_fresh_output_only(self):
        with self.assertRaises(ValueError):
            prepare.prepare(self.kjk, False, self.kjk / "copy")
        prepare.prepare(self.kjk, False, self.out)
        self.assertEqual(len(list(self.out.glob("*/*.wesl"))), 3)
        with self.assertRaises(ValueError):
            prepare.prepare(self.kjk, True, self.out)
        self.assertFalse((self.out / "control" / prepare.GUARD).exists())

    def test_shoulder_and_exclusions(self):
        for rgb in ((0, 0, 0), (0.25, 0.40, 0.45), (2, -1, 1), (float("inf"), 0, 0)):
            self.assertEqual(soften(rgb), rgb)
        self.assertEqual(soften((7, 1, 1), (1, .999, 1)), (7, 1, 1))
        previous = 0.45
        for x in (0.451, 0.75, 1, 1.5, 2, 4, 20, 65504):
            r, g, b = soften((x, x/2, x/4))
            self.assertLess(previous, r)
            self.assertLess(r, min(x, 1.00))
            self.assertEqual((g, b), (r/2, r/4))
            previous = r


if __name__ == "__main__":
    unittest.main()
