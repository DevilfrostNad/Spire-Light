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

import models_check as w


def png():
    def chunk(name, body=b""):
        return (struct.pack(">I", len(body)) + name + body
                + struct.pack(">I", zlib.crc32(name + body)))
    header = struct.pack(">IIBBBBB", 1280, 720, 8, 0, 0, 0, 0)
    return (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", header)
            + chunk(b"IDAT", zlib.compress(bytes(1281 * 720))) + chunk(b"IEND"))


LOG = "Spire Light PMBBM/PMHA01 added vertices: face=17 hair=0 cloth=9"


class ModelsTest(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        root = Path(temp.name)
        exe = root / ("kjk.exe" if os.name == "nt" else "kjk")
        exe.touch()
        exe.chmod(0o700)
        self.game = root / "game"
        (self.game / "Modules").mkdir(parents=True)
        for name in ("chitin.key", "dialog.tlk", "Modules/END_M01AA.RIM"):
            (self.game / name).touch()
        self.out = root / "output"
        self.args = ["--game", str(self.game), "--kjk", str(exe), "--out", str(self.out)]
        self.proc = self.enterContext(patch("subprocess.run", side_effect=self.fake))
        self.log = LOG
        self.desync = False

    def fake(self, cmd, cwd, env, **kwargs):
        self.assertEqual(env[w.SWITCH], cwd.name)
        self.assertNotIn("KJK_PROFILE", env)
        for key in ("KJK_HOME", "KJK_STORE", "KJK_SAVES", "KJK_SETTINGS"):
            self.assertTrue(Path(env[key]).is_relative_to(cwd))
        profile = tomllib.loads((cwd / "profile.toml").read_text())
        self.assertEqual([x.get("enabled", True) for x in profile["layers"]], [True, False, False])
        self.assertIn("--stage end_m01aa --body pmbbm --head pmha01", " ".join(cmd))
        self.assertNotIn("camera", cmd[-1])
        folder = cwd / "run"
        folder.mkdir()
        if cwd.name == "on":
            (folder / "kjk.log").write_text(self.log)
        blob = png()
        for tick in w.TICKS:
            self.assertIn(f"tick {tick}; anim {tick / 125:g}; wait ", cmd[-1])
            (folder / f"shot{tick}.png").write_bytes(blob)
            sim = dict(module=w.MODULE, tick=tick, hash=cwd.name if self.desync else str(tick))
            for tag in ("before", "after"):
                (folder / f"{tag}{tick}.json").write_text(json.dumps({"facts": {"sim": sim}}))
        return CompletedProcess(cmd, 0, "run folder: run\n", "")

    def test_dry(self):
        w.main(self.args + ["--dry-run"])
        self.assertFalse(self.out.exists())
        self.proc.assert_not_called()

    def test_pair(self):
        with patch.dict(os.environ, KJK_PROFILE="outside", KJK_SPIRE_MODELS="cloth"):
            w.main(self.args)
        self.assertEqual(self.proc.call_count, 2)
        self.assertEqual(len(list(self.out.glob("*.png"))), 6)
        self.assertEqual((self.out / "on.log").read_text().strip(), LOG)
        self.assertTrue(json.loads((self.out / "report.json").read_text())["target_geometry_logged"])
        self.assertEqual(w.details("\x1b[32m" + LOG + "\x1b[0m")[1], ["cloth", "face"])

    def test_missing_or_unrelated_log(self):
        self.log = ""
        w.main(self.args)
        self.assertFalse(json.loads((self.out / "report.json").read_text())["target_geometry_logged"])
        self.assertFalse(w.details(LOG.replace("PMHA01", "npc"))[1])
        self.assertFalse(w.details(LOG.replace("17", "0").replace("9", "0"))[1])

    def test_refusals(self):
        with self.assertRaises(ValueError):
            w.main(self.args[:-1] + [str(self.game / "output")])
        (self.game / "Modules/end_m01aa.mod").touch()
        with self.assertRaises(ValueError):
            w.main(self.args)
        self.proc.assert_not_called()
        with self.assertRaises(ValueError):
            w.check_png(png()[:-4])

    def test_desync(self):
        self.desync = True
        with self.assertRaisesRegex(ValueError, "состояния"):
            w.main(self.args)
        self.assertFalse(self.out.exists())


if __name__ == "__main__":
    unittest.main()
