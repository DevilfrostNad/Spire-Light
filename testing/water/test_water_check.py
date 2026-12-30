import json
import math
import os
from pathlib import Path
import struct
from subprocess import CompletedProcess
import tempfile
import tomllib
import unittest
from unittest.mock import patch
import zlib

import water_check as w


def rim():
    """Tiny synthetic module.ifo in a RIM. No game files or proprietary data."""
    keys = [b"Mod_Entry_" + key for key in (b"X", b"Y", b"Z", b"Dir_X", b"Dir_Y")]
    values = [5.0, -22.0, 3.0, 0.0, 1.0]
    root = struct.pack("<III", 0xffffffff, 0, 5)
    fields = b"".join(struct.pack("<IIf", 8, i, v) for i, v in enumerate(values))
    labels = b"".join(x.ljust(16, b"\0") for x in keys)
    indices = struct.pack("<5I", 0, 1, 2, 3, 4)
    header = b"IFO V3.2" + struct.pack("<12I", 56, 1, 68, 5, 128, 5, 208, 0, 208, 20, 228, 0)
    ifo = header + root + fields + labels + indices
    return (b"RIM V1.0" + struct.pack("<III", 0, 1, 20)
            + struct.pack("<16sH6xII", b"module", 2014, 52, len(ifo)) + ifo)


def png(color=0):
    def chunk(name, body=b""):
        return (struct.pack(">I", len(body)) + name + body
                + struct.pack(">I", zlib.crc32(name + body)))
    header = struct.pack(">IIBBBBB", 1280, 720, 8, 0, 0, 0, 0)
    return (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", header)
            + chunk(b"IDAT", zlib.compress((b"\0" + bytes([color]) * 1280) * 720)) + chunk(b"IEND"))


class WaterTest(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        root = Path(temp.name)
        exe = root / ("kjk.exe" if os.name == "nt" else "kjk")
        exe.touch()
        exe.chmod(0o700)
        self.game = root / "game"
        (self.game / "Modules").mkdir(parents=True)
        for f in ("chitin.key", "dialog.tlk", "Modules/manm26aa.rim"):
            (self.game / f).touch()
        self.lehon = self.game / "Modules/UNK_M41AA.RIM"
        self.lehon.write_bytes(rim())
        self.out = root / "output"
        self.args = ["--game", str(self.game), "--kjk", str(exe), "--out", str(self.out)]
        self.edit = lambda key, name, facts: None
        self.proc = self.enterContext(patch("subprocess.run", side_effect=self.fake))
        self.png = png()
        self.again = self.png
        self.use_shader = self.confirm_shader = False
        self.bad_camera = False
        self.log = "water_sdf: active=true water_y=0.1"
        self.version = "kjk 0.26.1"

    def fake(self, cmd, cwd, env, **kwargs):
        self.assertEqual(env["KJK_LEGACY_BLEND_MERGE"], "0")
        self.assertNotIn("KJK_SSR_DEBUG", env)
        for key in ("KJK_HOME", "KJK_STORE", "KJK_SAVES", "KJK_SETTINGS", "KJK_CAMERA_CSV"):
            self.assertTrue(Path(env[key]).is_relative_to(cwd))
        if "--version" in cmd:
            return CompletedProcess(cmd, 0, self.version, "")
        self.assertIn("wait 32f; screenshot again; dump repeat", cmd[-1])
        self.assertEqual(self.use_shader, "KJK_SHADER_DIR" in env)
        settings = json.loads(Path(env["KJK_SETTINGS"]).read_text())
        self.assertEqual(settings["display.msaa"], "1" if self.use_shader else "taa")
        log = self.log
        if self.use_shader:
            folder = Path(env["KJK_SHADER_DIR"])
            self.assertEqual(folder.parent, cwd.parent)
            self.assertEqual([p.name for p in folder.iterdir()], ["odyssey_water.wesl"])
            self.assertEqual((folder / "odyssey_water.wesl").read_bytes(),
                             b"let water_time = spire_ocean_time();\n")
            if self.confirm_shader:
                log += "\nINFO " + w.SHADER_LOG + str(folder)
        loc, tier, mode = cwd.name.split("-")
        module = cmd[cmd.index("--stage")+1]
        self.assertEqual(module, w.MODULES[loc])
        self.assertEqual(env["KJK_SSR"], tier)
        self.assertEqual(env["KJK_WATER"], "on")
        self.assertEqual(env["KJK_SPIRE_WATER"], mode)
        self.assertEqual(env["KJK_SPIRE_WATER_FREEZE"], "1")
        self.assertEqual(env["KJK_RT_REFLECTIONS"], "off")
        self.assertEqual(json.loads(Path(env["KJK_SETTINGS"]).read_text())["display.ssr"], tier)
        self.assertIn("wait world; tick 375; camera ", cmd[-1])
        self.assertIn("anim 3; wait 1500ms; wait 90f; dump before; screenshot water; dump after", cmd[-1])
        profile = tomllib.loads(Path(cmd[cmd.index("--profile")+1]).read_text())
        self.assertEqual([x.get("enabled", True) for x in profile["layers"]], [True, False, False])
        x, y, z, yaw, pitch, fov = map(float, cmd[-1].split("camera ")[1].split(";")[0].split())
        a, b = math.radians(yaw), math.radians(pitch)
        if self.bad_camera:
            a += 0.5
        row = (f"1,0.01,{x:.3f},{z:.3f},{-y:.3f},{math.cos(a)*math.cos(b):.5f},"
               f"{math.sin(b):.5f},{-math.sin(a)*math.cos(b):.5f},{fov:.3f}\n")
        Path(env["KJK_CAMERA_CSV"]).write_text("t,dt,x,y,z,fx,fy,fz,fov\n"+row*12)
        folder = cwd / "run"
        folder.mkdir()
        (folder / "kjk.log").write_text(log)
        (folder / "water.png").write_bytes(self.png)
        (folder / "again.png").write_bytes(self.again)
        for name in ("before", "after", "repeat"):
            facts = {"pipelines": {"failed": 0}, "sim": {"tick": 375, "hash": "same_" + module, "module": module},
                     "spire_water": {"enabled": mode == "on", "frozen": True, "ssr": tier, "sdf": True,
                                     "modern_water": True, "ssr_active": True}}
            self.edit(cwd.name, name, facts)
            (folder / (name + ".json")).write_text(json.dumps({"facts": facts}))
        return CompletedProcess(cmd, 0, "", "run folder: run\n")

    def test_matrix(self):
        with patch.dict(os.environ, KJK_LEGACY_BLEND_MERGE="1",
                        KJK_SSR_DEBUG="1", KJK_SSR="off", KJK_SHADER_DIR="unknown", KJK_SPIRE_WATER="invalid"):
            w.main(self.args)
        self.assertEqual(self.proc.call_count, 9)
        report = json.loads((self.out / "report.json").read_text())
        self.assertEqual(report["overrides"]["KJK_LEGACY_BLEND_MERGE"], "0")
        self.assertEqual(report["cameras"]["manaan"], [7.5, -1.5, 61.3, -125, -14, 75])
        self.assertEqual(report["lehon_view"], "shore")
        self.assertEqual(report["cameras"]["lehon"], [56, 147, 25, 135, -9, 75])
        self.assertEqual(len(report["runs"]), 8)
        self.assertEqual(len(list(self.out.glob("*.png"))), 8)
        html = (self.out / "compare.html").read_text(encoding="utf-8")
        self.assertNotIn("/*REPORT*/", html)
        self.assertIn('"identical": true', html)
        self.assertNotIn(str(self.game), json.dumps(report))

        self.assertIn('"stable": true', html)
        self.assertFalse(report["freeze_all"])

    def test_full_freeze(self):
        src = self.game.parent / "odyssey_water.wesl"
        original = (w.CLOCK + "\r\n").encode()
        src.write_bytes(original)
        args = self.args + ["--freeze-all", str(src)]
        self.assertRaisesRegex(ValueError, "версия", w.main, args)
        self.proc.assert_not_called()
        self.use_shader = True
        with patch.object(w, "WATER_SHA", w.hashlib.sha256((w.CLOCK + "\n").encode()).hexdigest()):
            w.main(args + ["--dry-run"])
            self.proc.assert_not_called()
            self.assertRaisesRegex(ValueError, "KJK_SHADER_DIR", w.main, args)
            self.confirm_shader = True
            w.main(args)
        self.assertEqual(original, src.read_bytes())
        report = json.loads((self.out / "report.json").read_text())
        self.assertTrue(report["freeze_all"])
        self.assertEqual(report["settings"]["display.msaa"], "1")
        self.assertEqual(w.SETTINGS["display.msaa"], "taa")
        self.assertNotIn(str(src), json.dumps(report))
        self.assertFalse(Path(self.proc.call_args.kwargs["env"]["KJK_SHADER_DIR"]).exists())

    def test_repeat(self):
        self.edit = lambda key, name, facts: name == "repeat" and facts["sim"].update(hash="other")
        self.assertRaisesRegex(ValueError, "симуляции", w.main, self.args)
        self.edit = lambda *args: None
        self.again = self.png[:-1]
        self.assertRaisesRegex(ValueError, "PNG", w.main, self.args)
        self.again = png(1)
        w.main(self.args)
        report = json.loads((self.out / "report.json").read_text())
        self.assertTrue(all(not r["repeat_identical"] for r in report["runs"].values()))
        self.assertIn('"stable": false', (self.out / "compare.html").read_text(encoding="utf-8"))

    def test_original_entry(self):
        w.main(self.args + ["--lehon-yaw", "0", "--manaan", "surf"])
        report = json.loads((self.out / "report.json").read_text())
        self.assertEqual(report["lehon_view"], "entry")
        self.assertEqual(report["cameras"]["manaan"], [-10, -30, 70, 180, -25, 70])
        self.assertEqual(report["cameras"]["lehon"], [5, -22, 4.7, 90, -5, 75])

    def test_sdf_optional_and_custom_angle(self):
        self.edit = lambda _, name, facts: facts["spire_water"].update(sdf=False)
        w.main(self.args + ["--lehon-yaw", "-90", "--manaan", "reel"])
        report = json.loads((self.out / "report.json").read_text())
        self.assertEqual(report["cameras"]["lehon"][3], 0)
        self.assertEqual(report["cameras"]["manaan"], [7.5, -1.5, 61.3, -125, -14, 75])
        self.assertIn('"sdf": false', (self.out / "compare.html").read_text(encoding="utf-8"))

    def test_dry(self):
        w.main(self.args + ["--dry-run"])
        self.proc.assert_not_called()
        self.assertFalse(self.out.exists())

    def test_reject_unsafe_paths(self):
        self.assertRaises(ValueError, w.main, self.args + ["--out", str(self.game / "unsafe")])
        self.out.mkdir()
        self.assertRaises(ValueError, w.main, self.args)
        self.proc.assert_not_called()

    def test_bad_rim(self):
        for bad in (b"", rim()[:-4], rim().replace(b"Mod_Entry_X", b"Mod_Entry_Y"),
                    rim().replace(b"Mod_Entry_Z", b"Mod_Entry_W")):
            self.lehon.write_bytes(bad)
            with self.assertRaises((ValueError, struct.error)):
                w.main(self.args)
        self.proc.assert_not_called()

    def test_bad_telemetry(self):
        for field, value in (("enabled", True), ("enabled", 0), ("ssr", "full"), ("frozen", False),
                             ("modern_water", False), ("ssr_active", False), ("sdf", "true")):
            self.edit = lambda key, name, facts: facts["spire_water"].update({field: value})
            self.assertRaises(ValueError, w.main, self.args)
        self.edit = lambda key, name, facts: facts.pop("spire_water")
        self.assertRaises(ValueError, w.main, self.args)
        self.assertFalse(self.out.exists())

    def test_bad_sim_and_changes(self):
        for field, value in (("module", "wrong"), ("tick", 300), ("hash", "changed")):
            self.edit = lambda key, name, facts: name == "after" and facts["sim"].update({field: value})
            self.assertRaises(ValueError, w.main, self.args)
        self.edit = lambda key, name, facts: key.endswith("on") and facts["sim"].update(hash="diff")
        self.assertRaises(ValueError, w.main, self.args)
        self.edit = lambda key, name, facts: "full" in key and facts["spire_water"].update(sdf=False)
        self.assertRaises(ValueError, w.main, self.args)
        self.assertFalse(self.out.exists())

    def test_bad_pipelines(self):
        for result in (None, {}, {"failed": False}, {"failed": 1}):
            with self.subTest(result=result):
                self.edit = lambda key, name, facts: name == "after" and facts.update(pipelines=result)
                with self.assertRaisesRegex(ValueError, "конвейеров"):
                    w.main(self.args)
                self.assertFalse(self.out.exists())

    def test_bad_camera_png_version_or_profile(self):
        self.bad_camera = True
        self.assertRaises(ValueError, w.main, self.args)
        self.bad_camera = False
        self.log = "look file: mod/other/looks/manm26aa.toml"
        self.assertRaises(ValueError, w.main, self.args)
        self.log = ""
        self.png = self.png[:-1]
        self.assertRaises(ValueError, w.main, self.args)
        self.version = "kjk 0.26.0"
        self.assertRaises(ValueError, w.main, self.args)
        self.assertFalse(self.out.exists())


if __name__ == "__main__":
    unittest.main()
