"""Synthetic K1 filenames, facts, console events and one-pixel PNGs."""
from contextlib import redirect_stdout
from io import StringIO
import json
from pathlib import Path
import struct
import tempfile
import unittest
import zlib

import module_coverage as coverage


def image():
    def chunk(tag, data):
        return struct.pack(">I", len(data)) + tag + data + struct.pack(">I", zlib.crc32(tag + data))
    return (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", 1, 1, 8, 2, 0, 0, 0))
            + chunk(b"IDAT", zlib.compress(b"\0\x12\x34\x56")) + chunk(b"IEND", b""))


class Coverage(unittest.TestCase):
    def setUp(self):
        self.root = Path(self.enterContext(tempfile.TemporaryDirectory())) / "PrivatePlayer"
        self.modules, self.qa = self.root / "modules", self.root / "qa"
        self.modules.mkdir(parents=True)
        self.qa.mkdir()
        for name in ("DANM14AC.rim", "danm14ac.mod", "tar_m02ac.MOD", "end_m01aa.rim", "liv_m99aa.rim",
                     "m12ab.rim", "danm13.rim", "tar_m02ad_s.rim", "stunt_03a.rim", "101PER.mod", "test.mod"):
            (self.modules / name).touch()

    def fact(self, label, module="danm14ac", **extra):
        path = self.qa / (label + ".json")
        path.parent.mkdir(parents=True, exist_ok=True)
        doc = {"facts": {"sim": {"module": module, "source": "live"}, **extra}}
        path.write_text(json.dumps(doc), encoding="utf-8")
        return path.parent

    def report(self, version=None):
        return coverage.collect(self.modules, [self.qa], version)

    def test_inventory_and_direct_frame(self):
        self.fact("snap", rtwp={"mode": "kjk.kotor.classic_rtwp"}, duel={"rules": "advanced"})
        (self.qa / "snap.png").write_bytes(image())
        self.fact("simulation", "tar_m02ac", duel={"rules": "ja"})
        (self.qa / "unrelated.png").write_bytes(image())
        report = self.report()
        self.assertEqual((report["total"], report["frames"]), (6, 1))
        self.assertEqual(report["planets"]["Дантуин"]["danm14ac"], {"classic": "frame"})
        self.assertEqual(report["load_only"], ["tar_m02ac"])
        self.assertEqual(report["missing"], ["danm13", "end_m01aa", "liv_m99aa", "m12ab"])

    def test_named_screenshot_and_version_scope(self):
        folder = self.fact("test/home/logs/run/s0", "TAR_M02AC", duel={"rules": "ja"})
        (folder / "kjk.log").write_text("INFO console: done: dump s0 (0 frames)\n"
                                        "INFO console: done: screenshot face0 (4 frames)\n", encoding="utf-8")
        (folder / "face0.png").write_bytes(image())
        (self.qa / "test/run.json").write_text('{"mode":"ja","spire":"1.3.0-dev.16"}')
        (folder / "manifest.json").write_text('{"git":"5a13aa7-dirty","profile":"PrivatePlayer"}')
        self.fact("other/snap", "tar_m02ac", rtwp={"mode": "kjk.kotor.classic_rtwp"})
        report = self.report()
        self.assertEqual(report["planets"]["Тарис"]["tar_m02ac"], {"ja": "frame", "classic": "load"})
        self.assertEqual(report["versions"], {"unknown": 1, "1.3.0-dev.16": 1})
        self.assertEqual(self.report("1.3.0-dev.16")["planets"]["Тарис"]["tar_m02ac"], {"ja": "frame"})
        self.assertEqual(self.report("1.3.0-dev.15")["frames"], 0)
        with redirect_stdout(StringIO()) as out:
            coverage.summary(report)
        self.assertNotIn("PrivatePlayer", out.getvalue() + json.dumps(report))

    def test_reused_labels_transition_missing_or_corrupt_file(self):
        folder = self.fact("a")
        self.fact("b", "tar_m02ac")
        self.fact("c", "liv_m99aa")
        self.fact("d", "m12ab")
        self.fact("e", "danm13")
        (folder / "kjk.log").write_text(
            "console: done: dump a\nconsole: done: screenshot repeat\n"
            "console: done: dump b\nconsole: done: screenshot repeat\n"
            "console: done: dump c\nmodule transition: module=m12ab\nconsole: done: screenshot changed\n"
            "console: done: dump d\nconsole: done: screenshot missing\n", encoding="utf-8")
        (folder / "repeat.png").write_bytes(image())
        (folder / "changed.png").write_bytes(image())
        (folder / "e.png").write_bytes(image()[:-4])
        report = self.report()
        self.assertEqual((report["frames"], len(report["load_only"])), (0, 5))
        self.assertEqual(report["issues"]["неоднозначная связь кадров"], 2)

    def test_faults_and_ambiguous_mode(self):
        self.fact("a", lifecycle={"loading_screen": True})
        self.fact("b", pipelines={"failed": 1})
        self.fact("c", sim={"module": "danm14ac", "script_faults": ["error"]})
        self.fact("d", sim={"module": "danm14ac", "source": "simulation"})
        self.fact("e", "tar_m02ac", rtwp={"mode": "kjk.kotor.classic_rtwp"}, duel={"rules": "ja"})
        self.fact("other/e", "liv_m99aa")
        (self.qa / "other/kjk.log").write_text("ERROR renderer failed")
        (self.qa / "invalid.json").write_text("{")
        for label in "abcde":
            (self.qa / (label + ".png")).write_bytes(image())
        report = self.report()
        self.assertEqual(report["frames"], 1)
        self.assertEqual(report["planets"]["Тарис"]["tar_m02ac"], {"unknown": "frame"})
        self.assertIn("danm14ac", report["missing"])
        self.assertIn("liv_m99aa", report["missing"])
        self.assertEqual(report["issues"]["ошибка чтения факта"], 1)


if __name__ == "__main__":
    unittest.main()
