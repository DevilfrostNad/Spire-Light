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

import volumetrics_check as w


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


def png():
    def chunk(name, body=b""):
        return (struct.pack(">I", len(body)) + name + body
                + struct.pack(">I", zlib.crc32(name + body)))
    header = struct.pack(">IIBBBBB", 1280, 720, 8, 0, 0, 0, 0)
    return (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", header)
            + chunk(b"IDAT", zlib.compress(bytes(1281 * 720))) + chunk(b"IEND"))


class VolumetricsTest(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        root = Path(temp.name)
        exe = root / ("kjk.exe" if os.name == "nt" else "kjk")
        exe.touch()
        exe.chmod(0o700)
        self.game = root / "game"
        (self.game / "Modules").mkdir(parents=True)
        for f in ("chitin.key", "dialog.tlk", "Modules/tar_m02ae.rim", "Modules/tat_m17aa.rim"):
            (self.game / f).touch()
        self.lower = self.game / "Modules/TAR_M03AE.RIM"
        self.lower.write_bytes(rim())
        self.out = root / "output"
        self.args = ["--game", str(self.game), "--kjk", str(exe), "--out", str(self.out)]
        self.edit = lambda key, name, facts: None
        self.proc = self.enterContext(patch("subprocess.run", side_effect=self.fake))
        self.png = png()
        self.bad_camera = False
        self.log = "KJK_FITTED_LIGHTS: 72 lights"
        self.version = "kjk 0.26.1"
        self.live = True

    def fake(self, cmd, cwd, env, **kwargs):
        self.assertEqual(env["KJK_LEGACY_BLEND_MERGE"], "0")
        self.assertNotIn("KJK_VOLUMETRICS_DEBUG", env)
        for key in ("KJK_HOME", "KJK_STORE", "KJK_SAVES", "KJK_SETTINGS", "KJK_CAMERA_CSV"):
            self.assertTrue(Path(env[key]).is_relative_to(cwd))
        if "--version" in cmd:
            return CompletedProcess(cmd, 0, self.version, "")
        tier, mode = cwd.name.split("-")
        stage = cmd[cmd.index("--stage")+1]
        module = stage.removeprefix("arena@")
        arena = stage.startswith("arena@")
        self.assertEqual(env["KJK_VOLUMETRICS"], tier)
        self.assertEqual(env["KJK_SPIRE_VOLUMETRICS"], mode)
        self.assertEqual(env["KJK_FOG_GRID"], "off")
        self.assertEqual(env["KJK_SS_OPT"], "on")
        self.assertEqual(env["KJK_AA"], "taa")
        self.assertEqual(env.get("KJK_FITTED_LIGHTS"), "on" if self.live else None)
        self.assertEqual(json.loads(Path(env["KJK_SETTINGS"]).read_text())["display.volumetrics"], tier)
        self.assertEqual(cmd[cmd.index("--lighting")+1], "enhanced")
        if arena:
            self.assertIn("tick 400; arena god; arena spawn", cmd[-1])
            self.assertEqual(cmd[-1].count("arena spawn "), 40)
            self.assertIn("wait 10f; tick 650; anim 5.2", cmd[-1])
            self.assertIn("camera 75 160 14 -40 -30 60", cmd[-1])
        else:
            self.assertIn("wait world; tick 375; anim 3", cmd[-1])
        profile = tomllib.loads(Path(cmd[cmd.index("--profile")+1]).read_text())
        self.assertEqual([x.get("enabled", True) for x in profile["layers"]], [True, False, False])
        folder = cwd / "run"
        folder.mkdir()
        (folder / "kjk.log").write_text(self.log)
        trace = "t,dt,x,y,z,fx,fy,fz,fov\n"
        moves = [c[7:] for c in cmd[-1].split("; ") if c.startswith("camera ")]
        for angle, move in zip(range(0, 181, 30), moves, strict=True):
            self.assertIn(f"wait 60f; dump before{angle}; screenshot pan{angle}; dump after{angle}", cmd[-1])
            x, y, z, yaw, pitch, fov = map(float, move.split())
            a, b = math.radians(yaw), math.radians(pitch)
            if self.bad_camera and angle == 60:
                a += 0.5
            row = (f"1,0.01,{x:.3f},{z:.3f},{-y:.3f},{math.cos(a)*math.cos(b):.5f},"
                   f"{math.sin(b):.5f},{-math.sin(a)*math.cos(b):.5f},{fov:.3f}\n")
            trace += row*60
            (folder / f"pan{angle}.png").write_bytes(self.png)
            for tag in ("before", "after"):
                name = tag + str(angle)
                budget = 10 if tier == "low" else 16
                facts = {"pipelines": {"failed": 0}, "sim": {"tick": 650 if arena else 375, "hash": "same_" + module, "module": module},
                         "spire_volumetrics": {"enabled": mode == "on", "active": True, "quality": tier,
                         "fog_grid": False, "candidates": 30, "budget": budget, "blades": 0,
                         "nonzero": budget-3, "selected": budget, "visible": budget if mode == "on" else budget-3}}
                self.edit(cwd.name, name, facts)
                (folder / (name + ".json")).write_text(json.dumps({"facts": facts}))
        Path(env["KJK_CAMERA_CSV"]).write_text(trace)
        return CompletedProcess(cmd, 0, "", "run folder: run\n")

    def test_matrix(self):
        with patch.dict(os.environ, KJK_LEGACY_BLEND_MERGE="1",
                        KJK_SS_OPT="off", KJK_FOG_GRID="on", KJK_VOLUMETRICS_DEBUG="1"):
            w.main(self.args)
        self.assertEqual(self.proc.call_count, 5)
        report = json.loads((self.out / "report.json").read_text())
        self.assertEqual(report["overrides"]["KJK_LEGACY_BLEND_MERGE"], "0")
        self.assertEqual(report["camera_source"], "passage")
        self.assertEqual(report["cameras"][3], [110, 116.5, 1.65, 90, -5, 75])
        self.assertEqual([c[3] for c in report["cameras"]], list(range(0, 181, 30)))
        self.assertEqual(len(report["runs"]), 4)
        self.assertEqual(len(list(self.out.glob("*.png"))), 28)
        html = (self.out / "compare.html").read_text(encoding="utf-8")
        self.assertNotIn("/*REPORT*/", html)
        self.assertIn('"identical": true', html)
        self.assertEqual(report["pairs"]["high"][2]["delta"], 3)
        self.assertEqual(report["pairs"]["high"][2]["nonzero_delta"], 0)
        self.assertNotIn(str(self.game), json.dumps(report))

    def test_reference_upper(self):
        w.main(self.args + ["--reference-camera"])
        report = json.loads((self.out / "report.json").read_text())
        self.assertEqual(report["camera_source"], "reference")
        self.assertEqual(report["cameras"][3], [108, 95, 9, 90, -30, 70])

    def test_lower_passage(self):
        w.main(self.args + ["--scene", "cantina"])
        report = json.loads((self.out / "report.json").read_text())
        self.assertEqual(report["camera_source"], "passage")
        self.assertEqual(report["cameras"][3], [110, 116.5, 1.65, 90, -5, 75])

    def test_lower_and_stock(self):
        self.live = False
        with patch.dict(os.environ, KJK_FITTED_LIGHTS="lamps"):
            w.main(self.args + ["--scene", "cantina", "--lights", "stock", "--reference-camera"])
        report = json.loads((self.out / "report.json").read_text())
        self.assertEqual(report["module"], "tar_m03ae")
        self.assertEqual(report["cameras"][3], [5, -22, 4.7, 90, -5, 75])

    def test_optional_arena_without_two_blades(self):
        w.main(self.args + ["--scene", "arena"])
        report = json.loads((self.out / "report.json").read_text())
        self.assertEqual(report["module"], "tat_m17aa")
        self.assertEqual(report["tick"], 650)
        self.assertEqual(report["pairs"]["low"][0]["on"]["blades"], 0)

    def test_unstable_or_unequal_counts_do_not_show_delta(self):
        def edit(key, name, facts):
            if name == "after0" or key.endswith("on") and name.endswith("30"):
                facts["spire_volumetrics"]["candidates"] += 1
        self.edit = edit
        w.main(self.args)
        p = json.loads((self.out / "report.json").read_text())["pairs"]["low"]
        self.assertEqual([x["delta"] for x in p[:3]], [None, None, 3])

    def test_dry(self):
        w.main(self.args + ["--dry-run"])
        self.proc.assert_not_called()
        self.assertFalse(self.out.exists())

    def test_bad_paths_and_metadata(self):
        self.assertRaises(ValueError, w.main, self.args + ["--out", str(self.game / "unsafe")])
        self.lower.write_bytes(rim()[:-3])
        self.assertRaises(ValueError, w.main, self.args + ["--scene", "cantina", "--reference-camera"])
        (self.game / "Modules/TAR_M02AE.MOD").touch()
        self.assertRaises(ValueError, w.main, self.args)
        self.out.mkdir()
        self.assertRaises(ValueError, w.main, self.args)
        self.proc.assert_not_called()

    def test_bad_telemetry(self):
        for field, value in (("enabled", True), ("enabled", 0), ("quality", "high"), ("active", False),
                             ("fog_grid", True), ("budget", 16), ("selected", 11), ("selected", 9),
                             ("visible", 12), ("nonzero", 8), ("candidates", 9), ("blades", -1), ("blades", True)):
            self.edit = lambda key, name, facts: facts["spire_volumetrics"].update({field: value})
            self.assertRaises(ValueError, w.main, self.args)
        self.edit = lambda key, name, facts: facts.pop("spire_volumetrics")
        self.assertRaises(ValueError, w.main, self.args)
        self.assertFalse(self.out.exists())

    def test_no_candidates(self):
        self.edit = lambda key, name, facts: facts["spire_volumetrics"].update(candidates=0, selected=0, visible=0, nonzero=0)
        self.assertRaises(ValueError, w.main, self.args)

    def test_changed_world(self):
        for field, value in (("module", "wrong"), ("tick", 300), ("hash", "changed")):
            self.edit = lambda key, name, facts: name == "after120" and facts["sim"].update({field: value})
            self.assertRaises(ValueError, w.main, self.args)
        self.edit = lambda key, name, facts: key.endswith("on") and facts["sim"].update(hash="diff")
        self.assertRaises(ValueError, w.main, self.args)
        self.assertFalse(self.out.exists())

    def test_bad_pipelines(self):
        for result in (None, {}, {"failed": False}, {"failed": 1}):
            with self.subTest(result=result):
                self.edit = lambda key, name, facts: name == "after120" and facts.update(pipelines=result)
                with self.assertRaisesRegex(ValueError, "конвейеров"):
                    w.main(self.args)
                self.assertFalse(self.out.exists())

    def test_bad_camera_png_version_or_profile(self):
        self.bad_camera = True
        self.assertRaises(ValueError, w.main, self.args)
        self.bad_camera = False
        self.log = "look file: mod/other/looks/tar_m02ae.toml"
        self.assertRaises(ValueError, w.main, self.args)
        self.log = ""
        self.png = self.png[:-1]
        self.assertRaises(ValueError, w.main, self.args)
        self.version = "kjk 0.26.0"
        self.assertRaises(ValueError, w.main, self.args)
        self.assertFalse(self.out.exists())


if __name__ == "__main__":
    unittest.main()
