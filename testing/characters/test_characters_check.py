"""Offline checks for characters_check. All model and engine data are synthetic."""
from contextlib import redirect_stdout
import io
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

import characters_check as w


def png(value=0):
    def chunk(name, body=b""):
        return (struct.pack(">I", len(body)) + name + body
                + struct.pack(">I", zlib.crc32(name + body)))

    header = struct.pack(">IIBBBBB", 1280, 720, 8, 0, 0, 0, 0)
    rows = (b"\x00" + bytes([value]) * 1280) * 720
    return (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", header)
            + chunk(b"IDAT", zlib.compress(rows)) + chunk(b"IEND"))


class CharacterTest(unittest.TestCase):
    def setUp(self):
        temp = self.enterContext(tempfile.TemporaryDirectory())
        self.enterContext(redirect_stdout(io.StringIO()))
        root = Path(temp)
        exe = root / ("kjk.exe" if os.name == "nt" else "kjk")
        exe.touch()
        exe.chmod(0o700)
        self.game = root / "game"
        (self.game / "Modules").mkdir(parents=True)
        for name in ("chitin.key", "dialog.tlk", "Modules/END_M01AA.RIM"):
            (self.game / name).touch()
        self.out = root / "output"
        self.pack = root / "Файлы мода"
        self.folder = self.pack / "Override"
        self.folder.mkdir(parents=True)
        self.manifest = self.pack / "spire-manifest.json"
        self.items = []
        for name in ("n_repsold.mdl", "n_repsold.mdx", "n_repsold01.tpc"):
            path = self.folder / name
            path.write_bytes(b"fixture" + name.encode())
            self.items.append(dict(name=name, source="jc", sha256=w.digest(path)))
        self.save()
        self.args = ["--game", str(self.game), "--kjk", str(exe), "--pack", str(self.pack),
                     "--out", str(self.out)]
        self.proc = self.enterContext(patch("subprocess.run", side_effect=self.fake))
        self.log = ""
        self.desync = False
        self.subject = "player"
        self.tamper = False
        self.portraits = "off"

    def save(self):
        self.manifest.write_text(json.dumps({"schema": 1, "files": self.items}), encoding="utf-8")

    def fake(self, cmd, cwd, env, **kwargs):
        self.assertEqual(env[w.SWITCH], "off")
        self.assertEqual(env[w.PORTRAITS], self.portraits)
        self.assertNotIn("KJK_PROFILE", env)
        for key in ("KJK_HOME", "KJK_STORE", "KJK_SAVES", "KJK_SETTINGS"):
            self.assertTrue(Path(env[key]).is_relative_to(cwd))
        path = Path(cmd[cmd.index("--profile") + 1])
        self.assertEqual(path, cwd / "profile.toml")
        profile = tomllib.loads(path.read_text(encoding="utf-8"))
        self.assertEqual(profile["game"], "k1")
        layers = profile["layers"]
        self.assertEqual([x.get("enabled", True) for x in layers[:3]], [True, False, False])
        if cwd.name == "on":
            self.assertEqual(len(layers), 4)
            self.assertEqual(layers[-1]["kind"], "mod_folder")
            self.assertTrue(layers[-1]["enabled"])
            layer = cwd / layers[-1]["path"]
            directories = {w.resource_path(item["name"]).parent.name for item in self.items}
            self.assertEqual({p.name for p in layer.iterdir()}, directories)
            for item in self.items:
                self.assertEqual(w.digest(layer / w.resource_path(item["name"])), item["sha256"])
            if self.tamper:
                (layer / "Override" / "n_repsold.mdl").write_bytes(b"edit")
        else:
            self.assertEqual(len(layers), 3)
            self.assertFalse((cwd / "assets").exists())
        body, head = w.SUBJECTS[self.subject]
        self.assertIn(f"--stage end_m01aa --body {body} --head {head}", " ".join(cmd))
        self.assertNotIn("camera", cmd[-1])
        folder = cwd / "run"
        folder.mkdir()
        (folder / "kjk.log").write_text(self.log, encoding="utf-8")
        for tick in w.TICKS:
            self.assertIn(f"tick {tick}; anim {tick / 125:g}; wait ", cmd[-1])
            (folder / f"shot{tick}.png").write_bytes(png(int(tick == 375 and cwd.name == "on")))
            facts = {"sim": dict(module=w.MODULE, tick=tick, hash=cwd.name if self.desync else str(tick))}
            if tick == 375:
                facts["light_probes"] = {"models": [{"name": "N_RepSold"}, {"name": "other"}]}
            for tag in ("before", "after"):
                (folder / f"{tag}{tick}.json").write_text(json.dumps({"facts": facts}), encoding="utf-8")
        return CompletedProcess(cmd, 0, "run folder: run\n", "")

    def test_dry(self):
        w.main(self.args + ["--dry-run"])
        self.assertFalse(self.out.exists())
        self.proc.assert_not_called()

    def test_isolated_layers(self):
        (self.pack / "mod.toml").write_text("extra", encoding="utf-8")
        with patch.dict(os.environ, KJK_PROFILE="outside", KJK_SPIRE_MODELS="cloth"):
            w.main(self.args)
        self.assertEqual(self.proc.call_count, 2)
        self.assertEqual(len(list(self.out.glob("*.png"))), 6)
        report = json.loads((self.out / "report.json").read_text(encoding="utf-8"))
        self.assertEqual(report["png_bytes_differ"], {"375": True, "1000": False, "2000": False})
        self.assertEqual(report["light_probe_names"]["on"]["375"], ["n_repsold"])
        self.assertEqual(report["light_probe_names"]["on"]["1000"], [])
        self.assertEqual(report["manifest_sha256"], w.digest(self.manifest))
        self.assertEqual(report["files"]["n_repsold.mdl"]["sha256"], self.items[0]["sha256"])

    def test_trask(self):
        self.subject = "trask"
        w.main(self.args + ["--subject", "trask"])

    def test_carth(self):
        self.subject = "carth"
        w.main(self.args + ["--subject", "carth"])

    def test_crew_pairs(self):
        for subject, prefix in (("bastila", "p_bastila"), ("canderous", "p_cand"),
                                ("jolee", "p_jolee"), ("juhani", "p_juhani"),
                                ("mission", "p_mission")):
            with self.subTest(subject=subject):
                args = w.command("kjk", "profile.toml", subject)
                self.assertEqual(args[args.index("--body") + 1], prefix + "bb")
                self.assertEqual(args[args.index("--head") + 1], prefix + "h")
                self.assertFalse(any("camera" in part for part in args))

    def test_mask_and_generated_profile(self):
        self.subject = "carth"
        self.portraits = "on"
        tga = struct.pack("<2xB9xHHBB3x", 2, 1, 1, 24, 0)
        for name, blob in (("p_carthh.mdl", b"fixture"), ("p_carthh.mdx", b"mesh"),
                           ("p_carthh01.tga", tga), ("p_carthh01_slp.tga", tga)):
            path = self.folder / name
            path.write_bytes(blob)
            self.items.append(dict(name=name, source="carth", sha256=w.digest(path)))
        profile = self.pack / "models" / "p_carthh.toml"
        profile.parent.mkdir()
        profile.write_bytes(w.FACIAL_SETTINGS)
        self.items.append(dict(name="models/p_carthh.toml", source="carth", generated=True,
                               sha256=w.digest(profile)))
        self.save()
        with patch.dict(os.environ, KJK_SPIRE_PORTRAITS="off"):
            w.main(self.args + ["--subject", "carth"])
        report = json.loads((self.out / "report.json").read_text(encoding="utf-8"))
        self.assertEqual(report["spire_portraits"], "on")
        self.assertEqual(self.proc.call_count, 2)

    def test_launcher_profile_variants(self):
        (self.pack / "models").mkdir()
        for stem, source in (("n_traskh", "trask"), ("p_carthh", "carth")):
            for ext in (".mdl", ".mdx"):
                path = self.folder / (stem + ext)
                path.write_bytes(b"fixture")
                self.items.append(dict(name=path.name, source=source, sha256=w.digest(path)))
        models = self.items.copy()

        def update(trask, carth):
            self.items = models.copy()
            for stem, source, data in (("n_traskh", "trask", trask), ("p_carthh", "carth", carth)):
                name = f"models/{stem}.toml"
                path = self.pack / name
                path.write_bytes(data)
                self.items.append(dict(name=name, source=source, generated=True, size=len(data),
                                       sha256=w.digest(path)))
            self.save()

        speech = b"# Spire Light\n[speech]\ncoarticulation = true\n"
        eyelids = b"# Spire Light\n[eyelids]\ngain = 1.08\nmax_turn = 30.0\n"
        for data in (speech, eyelids, w.FACIAL_SETTINGS):
            update(data, data)
            w.manifest(self.pack)
        for key, value in (("source", "trask"), ("size", 1), ("generated", False)):
            with self.subTest(key=key):
                update(speech, speech)
                self.items[-1][key] = value
                self.save()
                with self.assertRaises(ValueError):
                    w.manifest(self.pack)
        changed = eyelids.replace(b"1.08", b"1.09")
        for pair in ((speech, eyelids), (w.FACIAL_SETTINGS, speech), (changed, changed)):
            with self.subTest(pair=pair):
                update(*pair)
                with self.assertRaisesRegex(ValueError, "профиль"):
                    w.manifest(self.pack)
        update(eyelids, eyelids)
        path = self.pack / self.items[-1]["name"]
        path.write_bytes(changed)
        with self.assertRaises(ValueError):
            w.manifest(self.pack)
        path.unlink()
        self.items.pop()
        self.save()
        with self.assertRaisesRegex(ValueError, "состав"):
            w.manifest(self.pack)
        self.proc.assert_not_called()

    def test_bad_mask_relationships(self):
        original = self.items
        def asset(name, source="redrob"):
            path = self.folder / name
            path.write_bytes(b"fixture")
            return dict(name=name, source=source, sha256=w.digest(path))
        base, mask = asset("pmha01d1.tga"), asset("pmha01d1_slp.tga")
        for additions in ([mask], [base, mask, asset("pmha01d1_rm.tpc")],
                          [base, dict(mask, source="party")], [base, asset("pmha01d1_slp.tpc")],
                          [base, asset("pmha01d1_slp.txi")], [asset("n_repsold01_slp.tga")]):
            self.items = original + additions
            self.save()
            with self.assertRaisesRegex(ValueError, "маск"):
                w.main(self.args + ["--dry-run"])
        self.proc.assert_not_called()

    def test_refusals(self):
        for out in (self.game / "output", self.pack / "output", self.out.parent):
            with self.assertRaises(ValueError):
                w.main(self.args[:-1] + [str(out)])
        (self.game / "Modules/end_m01aa.mod").touch()
        with self.assertRaises(ValueError):
            w.main(self.args)
        self.proc.assert_not_called()
        with self.assertRaises(ValueError):
            w.check_png(png()[:-4])

    def test_no_skipped_layer(self):
        for error in ("The game starts without it.", "the profile does not open, so its mods are left out"):
            self.log = error
            with self.assertRaisesRegex(ValueError, "пропустил"):
                w.main(self.args)
            self.assertFalse(self.out.exists())

    def test_desync(self):
        self.desync = True
        with self.assertRaisesRegex(ValueError, "состояния"):
            w.main(self.args)
        self.assertFalse(self.out.exists())

    def test_changed_during_run(self):
        self.tamper = True
        with self.assertRaisesRegex(ValueError, "контрольная"):
            w.main(self.args)
        self.assertFalse(self.out.exists())

    def test_manifest(self):
        old = self.items
        for items in ([], [old[0]], old * 2, [dict(old[0], name="../mod.mdl")],
                      [dict(old[0], name="x.ncs")], [old[0], dict(old[1], source="another")],
                      [dict(old[0], sha256="d" * 64), *old[1:]], [dict(old[0], name="a.TGA")]):
            self.items = items
            self.save()
            with self.assertRaises(ValueError):
                w.main(self.args + ["--dry-run"])
        self.proc.assert_not_called()

    def test_extra_missing_or_modified(self):
        extra = self.folder / "extra.tga"
        extra.write_bytes(b"extra")
        with self.assertRaises(ValueError):
            w.main(self.args)
        extra.unlink()
        item = self.folder / "n_repsold.mdl"
        item.write_bytes(b"change")
        with self.assertRaises(ValueError):
            w.main(self.args)
        item.unlink()
        with self.assertRaises(ValueError):
            w.main(self.args)
        self.proc.assert_not_called()

    def test_symlink(self):
        path = self.folder / self.items[0]["name"]
        outside = path.rename(self.pack / "elsewhere")
        try:
            path.symlink_to(outside)
        except OSError:
            self.skipTest("Links unavailable")
        with self.assertRaises(ValueError):
            w.main(self.args)
        self.proc.assert_not_called()


if __name__ == "__main__":
    unittest.main()
