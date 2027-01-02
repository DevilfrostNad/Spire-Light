"""Synthetic PE and K1 fixtures. The subprocess boundary is always mocked."""
from contextlib import redirect_stdout
from io import StringIO
import json
import os
from pathlib import Path
import struct
import subprocess
import tempfile
from types import SimpleNamespace
import unittest
from unittest.mock import patch

import capture_modules as app
from test_module_coverage import image


class Capture(unittest.TestCase):
    def setUp(self):
        self.root = Path(self.enterContext(tempfile.TemporaryDirectory())).resolve()
        self.launch = self.enterContext(patch.object(app.subprocess, "run", side_effect=self.fake))
        self.free = self.enterContext(patch.object(app.shutil, "disk_usage", return_value=SimpleNamespace(free=20 << 30)))
        self.enterContext(patch.dict(os.environ, {"KJK_STALE": "1", "KJK_JA": "stale", "KJK_SHADER_DIR": "old"}))
        self.console = self.enterContext(redirect_stdout(StringIO()))
        self.paths = {name: self.root / name for name in ("engine", "k1", "k2", "cache", "out")}
        engine = self.paths["engine"]
        engine.mkdir()
        data = bytearray(128)
        data[:2] = b"MZ"
        struct.pack_into("<I", data, 60, 80)
        data[80:86], data[104:106] = b"PE\0\0\x64\x86", b"\x0b\x02"
        (engine / "kjk.exe").write_bytes(data)
        for notice in app.ENGINE["FILES"][1:-1]:
            (engine / notice).write_text("fixture")
        app.ENGINE["pack"](engine, self.root / "fixture.zip", combined=True)
        self.sha = app.ENGINE["sha"](engine / "kjk.exe")
        for game, exe in (("k1", "swkotor.exe"), ("k2", "swkotor2.exe")):
            root = self.paths[game]
            (root / "modules").mkdir(parents=True)
            for name in ("chitin.key", "dialog.tlk", exe):
                (root / name).touch()
        for name in ("end_m01aa.rim", "tar_m02ac.mod"):
            (self.paths["k1"] / "modules" / name).touch()
        self.paths["profile"] = self.root / "Мой профиль.toml"
        self.paths["profile"].write_text('schema_version=1\ngame="k1"\n[[layers]]\nkind="install"\n')
        self.paths["settings"] = self.root / "settings.json"
        self.paths["settings"].write_text('{"game.autosave":"true","display.grass":"true"}')

    def invoke(self, *args, **changes):
        values = {**self.paths, "sha256": self.sha.upper(), **changes}
        return app.main([s for k, v in values.items() for s in ("--" + k, str(v))] + list(args))

    def fake(self, cmd, *, cwd, env, timeout, **kwargs):
        module = cmd[cmd.index("--stage") + 1]
        self.assertEqual(cmd, [str(self.paths["engine"] / "kjk.exe"), "--profile", str(self.paths["profile"]),
                               "play", "--stage", module, "--walk", "--moves", "48s yaw 0", "--headless",
                               "--size", "1280x720", "--cmds", app.SCRIPT])
        self.assertEqual(timeout, 100)
        self.assertNotIn("KJK_STALE", env)
        self.assertEqual(env["KJK_LEGACY_BLEND_MERGE"], "0")
        self.assertEqual(env["KJK_SPIRE_LAYER_GUARD"], "on")
        self.assertEqual(env["KJK_SPIRE_DETAIL"], "people,armor,weapons,droids,stock-only")
        self.assertEqual(env["KJK_STORE"], str(self.paths["cache"]))
        for key, name in (("HOME", "home"), ("SAVES", "saves"), ("SETTINGS", "settings.json")):
            self.assertEqual(Path(env["KJK_" + key]), cwd / name)
        cfg = json.loads((cwd / "settings.json").read_bytes())
        self.assertEqual([cfg[k] for k in ("display.size", "display.lighting", "display.pbr", "display.msaa",
                                           "game.autosave", "display.grass")],
                         ["1280x720", "enhanced", "true", "4", "false", "true"])
        folder = cwd / "home/logs/fixture"
        folder.mkdir(parents=True)
        (folder / "view.json").write_text(json.dumps({"facts": {"sim": {"module": module, "source": "live"}}}))
        (folder / "view.png").write_bytes(image())
        return subprocess.CompletedProcess(cmd, 0)

    def test_isolated_classic_and_shared_cache(self):
        original = {p: p.read_bytes() for p in (self.paths["settings"], self.paths["profile"])}
        (self.paths["cache"] / "warmup").mkdir(parents=True)
        self.assertEqual(self.invoke("--module", "TAR_M02AC", "--module", "end_m01aa", "--module", "tar_m02ac"), 0)
        self.assertEqual(self.launch.call_count, 2)
        for call in self.launch.call_args_list:
            env = call.kwargs["env"]
            self.assertNotIn("KJK_JA", env)
            self.assertNotIn("KJK_SHADER_DIR", env)
            self.assertEqual(json.loads(Path(env["KJK_SETTINGS"]).read_bytes())["game.combat_mode"], "kjk.kotor.classic_rtwp")
        report = app.coverage.collect(self.paths["k1"] / "modules", [self.paths["out"]], app.SPIRE)
        self.assertEqual(report["frames"], 2)
        self.assertEqual(original, {p: p.read_bytes() for p in original})

    def test_clip_manifest_dry_run_and_capture(self):
        app.ENGINE["pack"](self.paths["engine"], self.root / "clips.zip", combined=True, clips=True)
        opts = ("--module", "tar_m02ac")
        self.assertEqual(self.invoke(*opts, "--dry-run"), 0)
        self.assertEqual(self.console.getvalue().split(), ["1.3.0-dev.17", "classic", "1", "tar_m02ac"])
        self.assertFalse(self.paths["out"].exists())
        self.launch.assert_not_called()
        self.assertEqual(self.invoke(*opts), 0)
        run = json.loads((self.paths["out"] / "tar_m02ac-classic/run.json").read_bytes())
        self.assertEqual((run["spire"], run["sha256"], run["exit_code"]), ("1.3.0-dev.17", self.sha, 0))
        for version, count in (("1.3.0-dev.16", 0), ("1.3.0-dev.17", 1)):
            report = app.coverage.collect(self.paths["k1"] / "modules", [self.paths["out"]], version)
            self.assertEqual(report["frames"], count)

    def test_reject_mixed_manifests_before_capture(self):
        manifest = self.paths["engine"] / "SPIRE-ENGINE.json"
        base = json.loads(manifest.read_bytes())
        clips = dict(base, spire="1.3.0-dev.17", clip_catalog_sha256=app.ENGINE["CLIP_SHA"])
        for bad in (dict(base, spire=clips["spire"]), dict(clips, spire=base["spire"]),
                    dict(clips, clip_catalog_sha256="0" * 64), dict(clips, stock_gear_sha256="0" * 64),
                    dict(clips, transitions_sha256="0" * 64), dict(clips, spire="1.3.0-dev.18"),
                    dict(clips, sha256="0" * 64), [], None):
            manifest.write_text(json.dumps(bad))
            with self.assertRaises(ValueError):
                self.invoke("--module", "end_m01aa")
        manifest.write_text('{"spire":"1.3.0-dev.18",' + json.dumps(clips)[1:])
        with self.assertRaises(ValueError):
            self.invoke("--module", "end_m01aa")
        self.assertFalse(self.paths["out"].exists() or self.paths["cache"].exists())
        self.launch.assert_not_called()

    def test_mismatched_dump_cannot_confirm_capture(self):
        app.ENGINE["pack"](self.paths["engine"], self.root / "clips.zip", combined=True, clips=True)

        def mixed(cmd, **kwargs):
            result = self.fake(cmd, **kwargs)
            path = kwargs["cwd"] / "home/logs/fixture/view.json"
            path.write_text(json.dumps(dict(json.loads(path.read_bytes()), spire=app.SPIRE)))
            return result

        self.launch.side_effect = mixed
        self.assertEqual(self.invoke("--module", "tar_m02ac"), 1)
        self.assertIn("кадр не подтверждён", self.console.getvalue())

    def test_missing_ja_limit_and_dry_run(self):
        ja, shaders = self.root / "JA", self.root / "shaders"
        shaders.mkdir()
        (ja / "GameData/base").mkdir(parents=True)
        (ja / "GameData/base/assets0.pk3").touch()
        report = self.root / "missing.json"
        report.write_text('{"missing":["end_m01aa","tar_m02ac"]}')
        opts = dict(mode="ja", ja=ja, shaders=shaders, missing=report, limit=1)
        self.assertEqual(self.invoke("--dry-run", **opts), 0)
        self.assertFalse(self.paths["out"].exists() or self.paths["cache"].exists())
        self.launch.assert_not_called()
        self.assertEqual(self.invoke(**opts), 0)
        self.launch.assert_called_once()
        env = self.launch.call_args.kwargs["env"]
        self.assertEqual((env["KJK_JA"], env["KJK_SHADER_DIR"]), (str(ja), str(shaders)))
        self.assertEqual(json.loads(Path(env["KJK_SETTINGS"]).read_bytes())["game.saber_rules"], "ja")

    def test_reject_unsafe_inputs_before_writing(self):
        for options in (dict(sha256="0" * 64), dict(mode="ja"), dict(out=self.paths["engine"] / "new"),
                        dict(cache=self.paths["k1"] / "scratch"), dict(out=self.root), dict(timeout=101),
                        dict(module="../end_m01aa"), dict(k2=self.paths["k1"]), dict(cache=self.paths["out"])):
            with self.subTest(options=options), self.assertRaises(ValueError):
                self.invoke(**{"module": "end_m01aa", **options})
        manifest = self.paths["engine"] / "SPIRE-ENGINE.json"
        doc = json.loads(manifest.read_bytes())
        del doc["stock_gear_sha256"]
        manifest.write_text(json.dumps(doc))
        with self.assertRaisesRegex(ValueError, "dev.16"):
            self.invoke("--module", "end_m01aa")
        self.assertFalse(self.paths["out"].exists() or self.paths["cache"].exists())
        self.launch.assert_not_called()

    def test_timeout_and_disk_reserve(self):
        self.launch.side_effect = subprocess.TimeoutExpired("synthetic", 100)
        self.free.side_effect = [SimpleNamespace(free=n << 30) for n in (20, 20, 12)]
        with self.assertRaisesRegex(ValueError, "12"):
            self.invoke("--module", "end_m01aa", "--module", "tar_m02ac")
        self.launch.assert_called_once()
        self.assertEqual(json.loads((self.paths["out"] / "end_m01aa-classic/run.json").read_bytes())["exit_code"], -1)
        self.assertFalse((self.paths["out"] / "tar_m02ac-classic").exists())


if __name__ == "__main__":
    unittest.main()
