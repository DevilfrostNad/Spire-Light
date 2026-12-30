import json
import os
from pathlib import Path
import struct
from subprocess import CompletedProcess
import tempfile
import tomllib
import unittest
from unittest.mock import patch
import zlib

import dantooine_check as t


def png():
    def chunk(name, body=b""):
        return (struct.pack(">I", len(body)) + name + body
                + struct.pack(">I", zlib.crc32(name + body)))
    header = struct.pack(">IIBBBBB", 1280, 720, 8, 0, 0, 0, 0)
    return (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", header)
            + chunk(b"IDAT", zlib.compress(bytes(1281 * 720))) + chunk(b"IEND"))


class DantooineTest(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        root = Path(temp.name)
        exe = root / ("kjk.exe" if os.name == "nt" else "kjk")
        exe.touch()
        exe.chmod(0o700)
        game = root / "game"
        (game / "modules").mkdir(parents=True)
        for f in ("chitin.key", "dialog.tlk", "modules/danm14aa.rim"):
            (game / f).touch()
        self.out = root / "output"
        self.args = ["--game", str(game), "--kjk", str(exe), "--out", str(self.out)]
        self.edit = lambda mode, name, doc: None
        self.proc = self.enterContext(patch("subprocess.run", side_effect=self.fake))
        self.png = png()

    def fake(self, cmd, cwd, env, **kwargs):
        self.assertNotIn("KJK_GRASS_CHUNKS", env)
        for key in ("KJK_HOME", "KJK_STORE", "KJK_SAVES", "KJK_SETTINGS"):
            self.assertTrue(Path(env[key]).is_relative_to(cwd))
        if "--version" in cmd:
            return CompletedProcess(cmd, 0, "kjk 0.26.1 (test)", "")
        mode = env[t.SWITCH]
        self.assertEqual(cmd[cmd.index("--stage") + 1], "danm14aa")
        self.assertIn("camera 163.2 139.3 2.4 90 -5 40; anim 3", cmd[-1])
        self.assertIn("dump before; screenshot dantooine; dump after", cmd[-1])
        profile = tomllib.loads(Path(cmd[cmd.index("--profile") + 1]).read_text())
        self.assertEqual([x.get("enabled", True) for x in profile["layers"]], [True, False, False])
        self.assertEqual(json.loads(Path(env["KJK_SETTINGS"]).read_text())["display.grass"], "true")
        folder = cwd / "run"
        folder.mkdir()
        (folder / "kjk.log").touch()
        (folder / "dantooine.png").write_bytes(self.png)
        samples = {"off": 600, "lite": 500, "full": 400}[mode]
        bands = {"off": [300, 0, 0], "lite": [180, 120, 0], "full": [150, 100, 50]}[mode]
        stages = ["before", "after"]
        if "dump start" in cmd[-1]:
            self.assertIn("anim run; tick run; wait 5s; dump start; wait 6s; dump end", cmd[-1])
            stages.extend(["start", "end"])
        for name in stages:
            tick = {"start": 900, "end": 1650}.get(name, 375)
            facts = {"sim": {"tick": tick, "hash": "same", "module": "danm14aa"},
                     "grass": {"texture": "test", "size": [128, 128], "missing_texture": False,
                               "tufts": 300, "spire_bands": bands.copy(), "spire_mode": mode,
                               "spire_far_m": t.RANGES[mode], "spire_fog": True,
                               "shown": 10, "entities": 20, "in_range": 6},
                     "vitals": {"frames": samples, "frame_ms": {"p50": 10, "p95": 15}}}
            doc = {"facts": facts, "frame": 100 + (samples if name == "end" else 0),
                   "elapsed_ms": 15000 if name == "end" else 9000}
            self.edit(mode, name, doc)
            (folder / (name + ".json")).write_text(json.dumps(doc))
        return CompletedProcess(cmd, 0, "", "run folder: run\n")

    def test_rounds(self):
        with patch.dict(os.environ, KJK_GRASS_CHUNKS="off", KJK_SPIRE_GRASS="invalid"):
            t.main(self.args + ["--rounds", "3"])
        report = json.loads((self.out / "report.json").read_text())
        self.assertEqual([r["mode"] for r in report["runs"]],
                         "off lite full lite full off full off lite".split())
        self.assertEqual(report["summary"]["off"]["mean_ms"], 10)
        self.assertAlmostEqual(report["summary"]["lite"]["delta_pct"], 20)
        self.assertEqual(report["summary"]["full"]["delta_ms"], 5)
        self.assertEqual(report["runs"][0]["timing"]["p95_ms"], 15)
        self.assertEqual(len(list(self.out.glob("*.png"))), 3)
        html = (self.out / "compare.html").read_text(encoding="utf-8")
        self.assertNotIn("/*REPORT*/", html)
        self.assertIn('"mean_ms": 15.0', html)

    def test_no_timing(self):
        t.main(self.args + ["--seconds", "0"])
        self.assertIsNone(json.loads((self.out / "report.json").read_text())["summary"])

    def test_dry(self):
        t.main(self.args + ["--dry-run"])
        self.proc.assert_not_called()
        self.assertFalse(self.out.exists())

    def test_reject_invalid_telemetry(self):
        for key, value in (("spire_mode", "auto"), ("spire_far_m", 0), ("spire_bands", [299, 0, 0]),
                           ("spire_bands", [150, 50, 100]), ("spire_bands", [299, True, 0]),
                           ("missing_texture", True), ("in_range", 0), ("spire_fog", 1)):
            with self.subTest(key=key), self.assertRaises(ValueError):
                self.edit = lambda mode, name, doc: doc["facts"]["grass"].update({key: value})
                t.main(self.args)
            self.assertFalse(self.out.exists())

    def test_reject_changed_world(self):
        self.edit = lambda mode, name, doc: mode == "lite" and doc["facts"]["sim"].update(hash="new")
        with self.assertRaises(ValueError):
            t.main(self.args)

    def test_bad_timing_preserves_images(self):
        self.edit = lambda mode, name, doc: name == "end" and doc.update(frame=0)
        t.main(self.args)
        self.assertIsNone(json.loads((self.out / "report.json").read_text())["summary"])
        self.assertTrue((self.out / "dantooine-full.png").is_file())

    def test_missing_percentiles(self):
        self.edit = lambda mode, name, doc: doc["facts"]["vitals"].update(frames=1)
        t.main(self.args)
        report = json.loads((self.out / "report.json").read_text())
        self.assertNotIn("p95_ms", report["runs"][0]["timing"])
        self.assertEqual(report["summary"]["off"]["mean_ms"], 10)

    def test_bad_args(self):
        for args in (["--seconds", "1"], ["--out", str(self.out.parent)]):
            with self.assertRaises(ValueError):
                t.main(self.args + args)
        self.proc.assert_not_called()

    def test_bad_png(self):
        self.png = self.png[:-1]
        with self.assertRaises(ValueError):
            t.main(self.args)
