"""Offline regression tests. All bytes originate in fixture.py."""
from contextlib import redirect_stdout
import hashlib
import io
import json
from pathlib import Path
import struct
from subprocess import CompletedProcess
import tempfile
import unittest
from unittest.mock import patch
import zipfile

import fixture
import integrate as app


class Pack(unittest.TestCase):
    def setUp(self):
        self.home = Path(self.enterContext(tempfile.TemporaryDirectory())).resolve()
        self.files = fixture.make_sources(self.home / "Папка с пробелами")
        self.dest = self.home / "Мой комплект"
        self.override = self.dest / "Override"

    def build(self, *keys, **kwargs):
        sources = {key: self.files[key] for key in keys} if keys else self.files
        return app.build(sources, self.dest, progress=lambda *_: None, **kwargs)

    def test_combine_by_family(self):
        self.build()
        app.verify(self.dest)
        manifest = (self.dest / app.REPORT).read_text(encoding="utf-8")
        self.assertNotIn(str(self.home.name), manifest)
        m = json.loads(manifest)
        self.assertEqual(set(m["sources"]), set(app.SOURCES))
        names = {row["name"]: row["source"] for row in m["files"]}
        self.assertEqual(len(names), 29)
        self.assertEqual(sum(f.endswith(".mdl") for f in names), 10)
        self.assertEqual(names["n_repsold_f01.tpc"], "jc")
        self.assertEqual(names["p_carthh01.tga"], "carth")
        self.assertEqual(names["p_carthbb01.tpc"], "party")
        self.assertEqual(names["n_traskh.mdl"], "trask")
        self.assertEqual(names["pmha01d1.tga"], "redrob")
        self.assertEqual(names["n_dorakh.mdx"], "dorak")
        self.assertFalse({"n_repsold_f01.tga", "p_carthh01.tpc", "p_carthh01.txi",
                          "n_traskh.tga", "appearance.2da", "pmha01.ncs", "dialog.tlk"} & set(names))
        self.assertEqual((self.override / "p_carthh.mdx").read_bytes(),
                         fixture.triangle("p_carthh", size=3.)[1])
        self.assertEqual({d["family"] for d in m["decisions"] if d["excluded"]},
                         {"carth_head", "uniform", "trask"})

    def test_cli_and_deterministic_manifest(self):
        with redirect_stdout(io.StringIO()):
            options = ["--out", str(self.dest), "--jc", str(self.files["jc"])]
            app.main(options + ["--dry-run"])
            self.assertFalse(self.dest.exists())
            app.main(options)
            app.main(["--out", str(self.dest), "--verify"])
            out = self.home / "second"
            app.build({"jc": self.files["jc"]}, out)
            self.assertEqual((self.dest / app.REPORT).read_bytes(), (out / app.REPORT).read_bytes())
            with self.assertRaises(ValueError):
                app.main(options)
        self.assertEqual(len(list(self.override.iterdir())), 6)

    def test_independent_inputs(self):
        for key in self.files:
            with self.subTest(key=key):
                self.build(key, dry_run=True)
        self.build("redrob")
        app.verify(self.dest)
        self.assertTrue((self.override / "n_traskh.txi").is_file())
        self.assertTrue((self.override / "p_carthh01.tpc").is_file())

    def test_duplicate_or_incomplete_winner_never_falls_back(self):
        src = self.files["carth"] / "Override"
        (src / "p_carthh01.tpc").write_bytes(fixture.tpc())
        with self.assertRaisesRegex(ValueError, "TPC"):
            self.build()
        (src / "p_carthh01.tpc").unlink()
        (src / "p_carthh.mdx").rename(src.parent / "p_carthh.mdx")
        with self.assertRaisesRegex(ValueError, "рядом"):
            self.build()
        (src.parent / "p_carthh.mdx").unlink()
        with self.assertRaisesRegex(ValueError, "MDL/MDX"):
            self.build()

    def test_reject_ambiguous_path(self):
        (self.files["carth"] / "P_CarthH.MDX").write_bytes(b"second variant")
        with self.assertRaisesRegex(ValueError, "несколько"):
            self.build("carth")

    def test_reject_traversal_and_zip_symlink(self):
        for case in ("../escape", r"..\escape", "/absolute", "C:/file", "link"):
            with self.subTest(case=case):
                zip_path = self.home / "input.zip"
                with zipfile.ZipFile(zip_path, "w") as archive:
                    info = zipfile.ZipInfo(case)
                    if case == "link":
                        info.external_attr = 0o120777 << 16
                    archive.writestr(info, "bad")
                    archive.writestr("pmha01.tga", fixture.tga())
                with self.assertRaisesRegex(ValueError, "ZIP"):
                    app.build({"redrob": zip_path}, self.dest, progress=lambda *_: None)
                self.assertFalse((self.home / "escape").exists())

    def test_corruption_and_k2(self):
        base = self.files["carth"] / "Override"
        model = base / "p_carthh.mdl"
        clean = model.read_bytes()
        for offset, value, message in ((8, 77, "Размер MDX"), (4, 17, "Повреждён"),
                                       (12, 4_285_200, "KOTOR II"), (52, 1, "Повреждён")):
            b = bytearray(clean)
            struct.pack_into("<I", b, offset, value)
            model.write_bytes(b)
            with self.assertRaisesRegex(ValueError, message):
                self.build()
            self.assertFalse(self.dest.exists())
            self.assertFalse(list(self.home.glob(".spire-*")))
        model.write_bytes(clean)
        (base / "p_carthh01.tga").write_bytes(fixture.tga()[:-1])
        with self.assertRaisesRegex(ValueError, "Повреждён"):
            self.build()

    def test_texture_only_and_limits(self):
        src = self.home / "tex"
        src.mkdir()
        (src / "pmha01.txi").write_text("mipmap 1")
        self.files["redrob"] = src
        with self.assertRaisesRegex(ValueError, "TXI"):
            self.build("redrob")
        (src / "pmha01.tpc").write_bytes(fixture.tpc()[:-1])
        with self.assertRaisesRegex(ValueError, "Повреждён"):
            self.build("redrob")
        (src / "pmha01.tpc").write_bytes(fixture.tpc())
        with patch.object(app, "MAX_TOTAL", 10), self.assertRaises(ValueError):
            self.build("redrob")
        self.build("redrob")
        app.verify(self.dest)

    def test_compare_overrides(self):
        self.build()
        other = self.home / "other"
        other.mkdir()
        names = ["P_CarthH01.TPC", "n_repsold_f01.tga", "pmbbm.mdL", "irrelevant.2da"]
        for name in names:
            (other / name).write_bytes(b"untouched")
        lines = []
        self.assertIn("— 3.", app.compare(other, self.dest, lines.append))
        self.assertIn("p_carthh01.tpc", lines[-3])
        self.assertIn("n_repsold_f01.tga", lines[-2])
        self.assertIn("pmbbm.mdl", lines[-1])
        self.assertTrue(all(f.read_bytes() == b"untouched" for f in other.iterdir()))
        with self.assertRaises(ValueError):
            app.compare(self.override, self.dest, lines.append)

    def test_companions(self):
        src = self.files["redrob"] / "Override"
        stem = "n_repsold_fh01"
        (src / (stem + "_rm.tpc")).write_bytes(struct.pack("<IfHHBB114x16x", 16, 1., 4, 4, 4, 1))
        with self.assertRaisesRegex(ValueError, "базовая"):
            self.build("redrob")
        (src / (stem + ".tga")).write_bytes(fixture.tga())
        (src / (stem + "_rm.txi")).write_bytes(b"mipmap 1")
        (src / (stem + "_h.tpc")).write_bytes(fixture.tpc())
        (src / (stem + "_e.tga")).write_bytes(fixture.tga())
        normal = src / (stem + "_n.tpc")
        normal.write_bytes(struct.pack("<IfHHBB114x4x", 0, 1., 2, 2, 1, 1))
        with self.assertRaisesRegex(ValueError, "цветовые"):
            self.build("redrob")
        normal.write_bytes(fixture.tpc())
        self.build("redrob")
        app.verify(self.dest)
        self.assertEqual(len(list(self.override.glob(stem + "*"))), 6)

    def test_portrait_masks_from_zip(self):
        source = self.home / "portraits.zip"
        stems = ["n_traskh", "p_carthh01", "p_bastilah04", "pfhb05", "pmhc04d",
                 "pmhc04d1", "pmhc04d2", "pmhc04d3"]
        rgba = struct.pack("<2xB9xHHBB", 10, 1, 1, 32, 8) + b"\x80\xff\x00\x00\xff"
        with zipfile.ZipFile(source, "w") as archive:
            for stem in stems:
                archive.writestr(f"Override/{stem}.tpc", fixture.tpc())
                archive.writestr(f"Override/{stem.upper()}_SLP.TGA", rgba)
            for name in ("p_carthh01_slp.txi", "p_carthh01_slp.tpc", "p_carthh02_slp.tga",
                         "p_bastilah01_slp.tga", "n_traskh01_slp.tga", "pmha01d4_slp.tga",
                         "pmha06_slp.tga", "n_dorakh_slp.tga", "n_repsold_fh01_slp.tga",
                         "p_bastilabb01_slp.tga", "pmha01_n_slp.tga", "pmha01_slp.mdl"):
                archive.writestr("Override/" + name, b"skip")
        self.files["redrob"] = source
        self.build("redrob")
        app.verify(self.dest)
        report = json.loads((self.dest / app.REPORT).read_text(encoding="utf-8"))
        self.assertEqual(report["version"], "0.8.0")
        self.assertEqual(len(report["files"]), 2 * len(stems))
        for stem in stems:
            self.assertEqual((self.override / (stem + "_slp.tga")).read_bytes(), rgba)

    def test_portrait_mask_refusals(self):
        source = self.home / "masks.zip"
        self.files["redrob"] = source
        for name, blob, reason in [
                ("pmha01d1_slp.tga", fixture.tga(), "базовая"),
                ("other/pmha01_slp.tga", fixture.tga(), "базовая"),
                ("pmha01_slp.tga", struct.pack("<2xB9xHHBB4x", 3, 2, 2, 8, 0), "RGB"),
                ("pmha01_slp.tga", struct.pack("<2xB9xHHBB8x", 2, 2, 2, 16, 0), "RGB"),
                ("pmha01_slp.tga", struct.pack("<xBB9xHHBB12x", 1, 2, 2, 2, 24, 0), "RGB"),
                ("pmha01_slp.tga", struct.pack("<2xB9xHHBB6x", 2, 2, 1, 24, 0), "пропорции")]:
            with self.subTest(name=name, reason=reason):
                with zipfile.ZipFile(source, "w") as archive:
                    archive.writestr("pmha01.tga", fixture.tga())
                    archive.writestr(name, blob)
                with self.assertRaisesRegex(ValueError, reason):
                    self.build("redrob")
                self.assertFalse(self.dest.exists())

    def test_mask_and_rm_are_exclusive_per_texture(self):
        folder = self.files["redrob"] / "Override"
        (folder / "pmha01_slp.tga").write_bytes(fixture.tga())
        (folder / "pmha01d1_rm.tga").write_bytes(fixture.tga())
        for ext, blob in (("tga", fixture.tga()), ("tpc", fixture.tpc())):
            conflict = folder / ("pmha01_rm." + ext)
            conflict.write_bytes(blob)
            with self.assertRaisesRegex(ValueError, "_rm"):
                self.build("redrob")
            conflict.unlink()
        self.build("redrob")
        app.verify(self.dest)
        self.assertTrue((self.override / "pmha01d1_rm.tga").is_file())
        self.assertTrue((self.override / "pmha01_slp.tga").is_file())

    def add_profiles(self):
        folder = self.dest / "models"
        folder.mkdir()
        report = self.dest / app.REPORT
        doc = json.loads(report.read_text(encoding="utf-8"))
        for stem in app.HEADS:
            owner = next((r for r in doc["files"] if r["name"] == stem + ".mdl"), None)
            if owner:
                name = f"models/{stem}.toml"
                (self.dest / name).write_bytes(app.FACIAL_SETTINGS)
                doc["files"].append(dict(name=name, family=owner["family"], source=owner["source"],
                                         generated=True, size=len(app.FACIAL_SETTINGS),
                                         sha256=hashlib.sha256(app.FACIAL_SETTINGS).hexdigest()))
        report.write_text(json.dumps(doc), encoding="utf-8")
        return folder

    def test_verify_generated_profiles(self):
        self.build("trask")
        folder = self.add_profiles()
        app.verify(self.dest)
        profile = folder / "n_traskh.toml"
        profile.write_bytes(b"[speech]\ncoarticulation = false\n")
        with self.assertRaisesRegex(ValueError, "изменился"):
            app.verify(self.dest)
        profile.write_bytes(app.FACIAL_SETTINGS)
        report = self.dest / app.REPORT
        doc = json.loads(report.read_text(encoding="utf-8"))
        for key, value in (("source", "party"), ("name", "models/../mod.toml"), ("sha256", "0" * 64)):
            with self.subTest(key=key):
                row = doc["files"][-1]
                original, row[key] = row[key], value
                report.write_text(json.dumps(doc), encoding="utf-8")
                with self.assertRaisesRegex(ValueError, "профиль"):
                    app.verify(self.dest)
                row[key] = original
        report.write_text(json.dumps(doc), encoding="utf-8")
        profile.rename(folder / "p_carthh.toml")
        with self.assertRaisesRegex(ValueError, "состав"):
            app.verify(self.dest)

    def test_extra_or_changed_resource(self):
        self.build("jc")
        f = self.override / "spare.2da"
        f.write_bytes(b"x")
        with self.assertRaises(ValueError):
            app.verify(self.dest)
        f.unlink()
        (self.override / "n_repsold01.tpc").write_bytes(fixture.tpc(0))
        with self.assertRaisesRegex(ValueError, "изменился"):
            app.verify(self.dest)

    def test_output_inside_source(self):
        self.dest = self.files["trask"] / "output"
        with self.assertRaisesRegex(ValueError, "вне источника"):
            self.build("trask")

    def test_install_checks_kjk_and_revision(self):
        (self.files["carth"] / "Override" / "p_carthh01_slp.tga").write_bytes(fixture.tga())
        self.build()
        self.add_profiles()
        exe = self.home / "kjk.exe"
        exe.touch(mode=0o755)
        inspect = dict(game="k1", id=app.MOD_ID)
        plan = dict(dry_run=True, rev=12)
        row = dict(name=app.MOD_ID, enabled=True)
        def run(*replies):
            calls = []
            def fake(args, **kw):
                calls.append(args)
                response = replies[len(calls) - 1]
                if response is None:
                    return CompletedProcess(args, 2, "", "refused")
                return CompletedProcess(args, 0, json.dumps(dict(ok=True, **response)), "")
            with patch.object(app.subprocess, "run", fake):
                result = app.install(exe, self.dest, progress=lambda *_: None)
            return result, calls
        result, calls = run(inspect, plan, {}, dict(game="k1", mods=[row]))
        self.assertIn("включён", result)
        self.assertEqual([cmd[2] for cmd in calls], ["inspect", "add", "add", "list"])
        self.assertIn("--dry-run", calls[1])
        self.assertEqual(calls[2][4:6], ["--expect-rev", "12"])
        self.assertTrue(all(c[-3:] == ["--game", "k1", "--json"] for c in calls))
        result, calls = run(inspect, plan, {"status": "pending"})
        self.assertIn("ожидает", result)
        self.assertEqual(len(calls), 3)
        row["enabled"] = False
        self.assertIn("не активен", run(inspect, plan, {}, dict(game="k1", mods=[row]))[0])
        for bad in ([None], [{"game": "tsl"}], [inspect, None], [inspect, {}],
                    [inspect, dict(plan, pauses=["other"])], [inspect, plan, None]):
            with self.assertRaises(ValueError):
                run(*bad)


if __name__ == "__main__":
    unittest.main()
