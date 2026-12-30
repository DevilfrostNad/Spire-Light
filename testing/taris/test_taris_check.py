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

import taris_check as t


def png():
    def chunk(name, body=b""):
        return (struct.pack(">I", len(body)) + name + body
                + struct.pack(">I", zlib.crc32(name + body)))
    header = struct.pack(">IIBBBBB", 1280, 720, 8, 0, 0, 0, 0)
    return (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", header)
            + chunk(b"IDAT", zlib.compress(bytes(1281 * 720))) + chunk(b"IEND"))


class TarisTest(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        root = Path(temp.name)
        exe = root / ("kjk.exe" if os.name == "nt" else "kjk")
        exe.touch()
        exe.chmod(0o700)
        game = root / "game"
        (game / "modules").mkdir(parents=True)
        for f in ("chitin.key", "dialog.tlk", "modules/tar_m03ae.rim"):
            (game / f).touch()
        self.bake = root / "bake"
        self.bake.mkdir()
        for f in ("fingerprint.txt", "probes-hybrid.bin", "test.klm"):
            (self.bake / f).write_bytes(b"fixture")
        self.out = root / "output"
        self.args = ["--game", str(game), "--kjk", str(exe)]
        self.pair = self.args + ["--out", str(self.out)]
        self.dialogue = self.pair + ["--bake", str(self.bake), "--talk", "npc_test"]
        self.edit = lambda mode, name, facts: None
        self.proc = self.enterContext(patch("subprocess.run", side_effect=self.fake))

    def fake(self, cmd, cwd, env, **kwargs):
        self.assertNotIn("KJK_BLOOM", env)
        for key in ("KJK_HOME", "KJK_STORE", "KJK_SAVES", "KJK_SETTINGS"):
            self.assertTrue(Path(env[key]).is_relative_to(cwd))
        result = lambda text: CompletedProcess(cmd, 0, text, "")
        if "--version" in cmd:
            return result("kjk 0.26.1 (test)")
        if "find" in cmd:
            self.assertEqual(cmd[1:], ["mod", "find", "characters", "--game", "k1", "--module", "tar_m03ae"])
            return result("tag npc_test")
        mode = env[t.SWITCH]
        self.assertEqual(mode, cwd.name)
        self.assertEqual(cmd[cmd.index("--stage") + 1], "tar_m03ae")
        self.assertNotIn("--walk", cmd)
        self.assertIn("dump before; screenshot cantina; dump after", cmd[-1])
        profile = tomllib.loads(Path(cmd[cmd.index("--profile") + 1]).read_text())
        self.assertEqual([x.get("enabled", True) for x in profile["layers"]], [True, False, False])
        folder = cwd / "run"
        folder.mkdir()
        (folder / "kjk.log").touch()
        (folder / "cantina.png").write_bytes(png())
        for name in ("before", "after"):
            talk = "--talk" in cmd
            facts = {"sim": {"tick": 250, "hash": "same", "module": "tar_m03ae"},
                     "light_probes": {"on": True, "probes": 48, "with_light": 45, "objects_probed": 3,
                                      "spire_hybrid": "--bake" in cmd, "spire_enabled": mode == "on",
                                      "spire_heads": int(mode == "on" and talk)}}
            if talk:
                facts["dialogue"] = {"dialog": "d", "entry": 0, "said": "omitted"}
            self.edit(mode, name, facts)
            (folder / (name + ".json")).write_text(json.dumps({"facts": facts}))
        return result("run folder: run\n")

    def test_dialogue(self):
        with patch.dict(os.environ, KJK_BLOOM="0", KJK_SPIRE_HEAD_PROBES="invalid"):
            t.main(self.dialogue)
        report = json.loads((self.out / "report.json").read_text())
        self.assertTrue(report["png_bytes_identical"])
        self.assertNotIn("omitted", str(report))
        compare = (self.out / "compare.html").read_text(encoding="utf-8")
        for file in ("cantina-off.png", "cantina-on.png", "report.json"):
            self.assertIn(file, compare)
            self.assertTrue((self.out / file).is_file())
        self.assertNotIn("https://", compare)
        self.assertEqual(report["captures"]["on"]["light_probes"]["spire_heads"], 1)

    def test_control(self):
        t.main(self.pair)
        self.assertEqual(len(list(self.out.glob("*.png"))), 2)

    def test_listing(self):
        t.main(self.args + ["--list-actors"])
        self.assertFalse(self.out.exists())

    def test_dry(self):
        t.main(self.dialogue + ["--dry-run"])
        self.proc.assert_not_called()
        self.assertFalse(self.out.exists())

    def test_reject_invalid_telemetry(self):
        for key, value in (("spire_hybrid", False), ("spire_heads", 0), ("spire_heads", True),
                           ("spire_enabled", False), ("on", False), ("with_light", 0)):
            with self.subTest(key=key), self.assertRaises(ValueError):
                self.edit = lambda mode, name, f: mode == "on" and f["light_probes"].update({key: value})
                t.main(self.dialogue)
            self.assertFalse(self.out.exists())

    def test_changed_line(self):
        self.edit = lambda mode, name, f: name == "after" and f["dialogue"].update(entry=1)
        with self.assertRaises(ValueError):
            t.main(self.dialogue)

    def test_changed_sim(self):
        self.edit = lambda mode, name, f: mode == "on" and f["sim"].update(hash="other")
        with self.assertRaises(ValueError):
            t.main(self.dialogue)

    def test_bad_args(self):
        for args in (["--talk", "npc"], ["--tick", "-1"], ["--out", str(self.bake)]):
            with self.assertRaises(ValueError):
                t.main(self.pair + args)
        (self.bake / "probes-hybrid.bin").unlink()
        with self.assertRaises(ValueError):
            t.main(self.dialogue)
        self.proc.assert_not_called()

    def test_png_validation(self):
        with self.assertRaises(ValueError):
            t.check_png(png()[:-1])
