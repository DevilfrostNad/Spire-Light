import json
import os
from pathlib import Path
import tempfile
import tomllib
import unittest
from unittest.mock import patch
from subprocess import CompletedProcess
from zipfile import ZipFile
from scene_check import main, CAMERAS


class SceneTest(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        root = Path(temp.name)
        self.exe = root / ("kjk.exe" if os.name == "nt" else "kjk")
        self.exe.touch()
        self.exe.chmod(0o700)
        self.game = root / "game"
        self.game.mkdir()
        (self.game / "modules").mkdir()
        (self.game / "modules/end_m01aa.rim").touch()
        for f in ("chitin.key", "dialog.tlk"):
            (self.game / f).touch()
        self.mod = root / "test.zip"
        with ZipFile(self.mod, "w") as z:
            z.writestr("mod.toml", '[mod]\nid="spire-light-lite"\ngame="k1"\nengine_api="0.4"\n'
                       '[capabilities]\nassets=true\nlighting=true\n')
            z.writestr("looks/end_m01aa.toml", "pbr_specular=1.1")
            z.writestr("looks/end_m01ab.toml", "pbr_specular=1.2")
            z.writestr("lighting/kinds.toml", "schema_version=1")
            z.writestr("override/lhr_lit01_n.tga", b"fixture")
        self.out = root / "out"
        self.args = ["--game", str(self.game), "--kjk", str(self.exe), "--mod", str(self.mod),
                     "--out", str(self.out)]
        self.skip = False
        self.fitted = None

    def fake(self, cmd, cwd, env, **kwargs):
        self.assertNotIn("KJK_BLOOM", env)
        if "--version" in cmd:
            return CompletedProcess(cmd, 0, "kjk 0.26.1 (test)", "")
        self.assertEqual(env.get("KJK_FITTED_LIGHTS"), self.fitted)
        self.assertEqual(cmd[1], "--profile")
        self.assertEqual(cmd[3:7], ["play", "--stage", "end_m01aa", "--walk"])
        layers = tomllib.loads(Path(cmd[2]).read_text())["layers"]
        self.assertEqual([x.get("enabled", True) for x in layers[:3]], [True, False, False])
        on = len(layers) == 4
        if on:
            self.assertTrue((cwd / layers[-1]["path"] / "mod.toml").is_file())
        scene = cmd[-1].split("screenshot ")[-1].split(";")[0]
        self.assertIn("camera " + CAMERAS[scene], cmd[-1])
        folder = cwd / "run"
        folder.mkdir()
        log = "look file: mod/spire-light-lite/looks/end_m01aa.toml" if on and not self.skip else ""
        (folder / "kjk.log").write_text(log)
        (folder / (scene + ".png")).write_bytes(
            b"\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x05\x00\x00\x00\x02\xd0"
            + cwd.name.encode() + b"IEND\xaeB\x60\x82")
        return CompletedProcess(cmd, 0, "", "run folder: run\n")

    def test_pairs(self):
        with patch.dict(os.environ, KJK_BLOOM="0", KJK_FITTED_LIGHTS="off"), patch("subprocess.run", side_effect=self.fake):
            main(self.args)
        self.assertEqual(len(list(self.out.glob("*.png"))), 4)
        self.assertEqual(json.loads((self.out / "report.json").read_text())["fitted_lights"], "auto")

    def test_force_lights(self):
        for value in ("on", "off"):
            self.fitted = value
            directory = self.out.with_name(value)
            with self.subTest(value=value), patch("subprocess.run", side_effect=self.fake):
                main(self.args[:-1] + [str(directory), "--fitted-lights", value])
                report = json.loads((directory / "report.json").read_text())
                self.assertEqual(report["fitted_lights"], value)
                self.assertEqual(len(report["png_sha256"]), 4)

    def test_no_mod(self):
        self.skip = True
        with patch("subprocess.run", side_effect=self.fake), self.assertRaisesRegex(ValueError, "Профиль"):
            main(self.args)
        self.assertFalse(self.out.exists())

    def test_dry(self):
        with patch("subprocess.run") as run:
            main(self.args + ["--dry-run"])
            run.assert_not_called()
        self.assertFalse(self.out.exists())

    def test_unsafe_member(self):
        with ZipFile(self.mod, "a") as z:
            z.writestr("../game/unsafe", "bad")
        with self.assertRaises(ValueError):
            main(self.args + ["--dry-run"])

    def test_wrong_game(self):
        (self.game / "modules/end_m01aa.rim").unlink()
        with self.assertRaisesRegex(ValueError, "end_m01aa"):
            main(self.args + ["--dry-run"])

    def test_overwrite(self):
        self.out.mkdir()
        with self.assertRaises(ValueError):
            main(self.args + ["--dry-run"])
