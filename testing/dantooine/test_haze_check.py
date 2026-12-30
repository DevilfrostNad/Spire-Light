import json
from pathlib import Path
from subprocess import CompletedProcess
import tomllib
import unittest
from zipfile import ZipFile

import haze_check as h
import test_dantooine_check as base

MANIFEST = """[mod]
id = "spire-light-dantooine-haze"
name = "Spire Light - Dantooine Haze"
version = "0.4.0"
game = "k1"
tier = 1
engine_api = "0.4"
repository = "https://github.com/DevilfrostNad/Spire-Light"
description = "test"
redistributable = false
[capabilities]
assets = true
"""


class HazeTest(unittest.TestCase):
    def setUp(self):
        base.DantooineTest.setUp(self)
        self.archive = self.out.parent / "Spire-Light-Dantooine-Haze-0.4.0.zip"
        self.args.extend(["--mod", str(self.archive)])
        self.pack()
        self.log = (f"look file: mod/{h.MOD}/{h.LOOK}\nsky haze: SkyHazeLook {{ "
                    + ", ".join(f"{k}: {v}" for k, v in h.HAZE.items()) + " }\n")

    def pack(self, extra="", manifest=MANIFEST):
        with ZipFile(self.archive, "w") as archive:
            archive.writestr("mod.toml", manifest)
            archive.writestr("README.md", "description")
            archive.writestr(h.LOOK, "[sky_haze]\n" + "\n".join(f"{k}={v}" for k, v in h.HAZE.items()))
            if extra:
                archive.writestr(extra, "test")

    def fake(self, cmd, cwd, env, **kwargs):
        if "--version" in cmd:
            return CompletedProcess(cmd, 0, "kjk 0.26.1", "")
        self.assertEqual(env[h.scene.SWITCH], "off")
        self.assertNotIn("KJK_SKY_HAZE", env)
        self.assertEqual(cmd, h.scene.command(Path(cmd[0]), cwd / "profile.toml", 0))
        layers = tomllib.loads((cwd / "profile.toml").read_text())["layers"]
        self.assertEqual(layers[3:], [dict(kind="mod_folder", name=h.MOD, path="../mod")]
                         if cwd.name == "on" else [])
        self.assertTrue((cwd.parent / "mod" / h.LOOK).is_file())
        (cwd / "kjk.log").write_text(self.log if cwd.name == "on" else "")
        (cwd / "dantooine.png").write_bytes(self.png)
        for tag in ("before", "after"):
            sim = dict(module="danm14aa", tick=375, hash="same")
            self.edit(cwd.name, tag, sim)
            (cwd / (tag + ".json")).write_text(json.dumps(dict(facts=dict(sim=sim))))
        return CompletedProcess(cmd, 0, "run folder: .", "")

    def test_pair(self):
        h.main(self.args)
        self.assertEqual(self.proc.call_count, 3)
        html = (self.out / "index.html").read_text(encoding="utf-8")
        for mode in ("on", "off"):
            name = f"haze-{mode}.png"
            self.assertIn(name, html)
            self.assertEqual((self.out / name).read_bytes(), self.png)
        self.assertEqual(json.loads((self.out / "report.json").read_text())["sim_hash"], "same")

    def test_dry(self):
        h.main(self.args + ["--dry-run"])
        self.proc.assert_not_called()
        self.assertFalse(self.out.exists())

    def test_reject_files(self):
        for extra in ("../escape", "scripts/start.lua"):
            self.pack(extra)
            self.assertRaises(ValueError, h.main, self.args)
        self.pack(manifest=MANIFEST + "scripts = true\n")
        self.assertRaises(ValueError, h.main, self.args)
        self.proc.assert_not_called()

    def test_logs(self):
        good = self.log
        for bad in (good.splitlines()[0], good.replace(h.MOD, "other"), good.replace("32.0", "33.0")):
            self.log = bad
            self.assertRaises(ValueError, h.main, self.args)
            self.assertFalse(self.out.exists())

    def test_sim(self):
        for key, value in (("hash", "other"), ("module", "wrong"), ("tick", 378)):
            self.edit = lambda mode, name, sim: sim.update({key: value}) if mode == "on" else None
            self.assertRaises(ValueError, h.main, self.args)
            self.assertFalse(self.out.exists())
