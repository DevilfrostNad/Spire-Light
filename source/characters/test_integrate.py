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

    def test_tga_rle_and_footer_boundaries(self):
        src = self.home / "Пакет"
        src.mkdir()
        self.files["redrob"] = src
        (src / "pmha01.tga").write_bytes(fixture.tga())
        mask = src / "pmha01_slp.tga"
        # The first RLE header is the last byte of the first chunk.
        header = struct.pack("<BxB9xHHBB", 109, 10, 2, 2, 24, 0) + bytes(109)
        body = bytes([129, 1, 2, 3, 1, 4, 5, 6, 7, 8, 9])
        footer = bytes(8) + b"TRUEVISION-XFILE.\x00"
        valid = header + body + footer
        with patch.object(app, "CHUNK", 128):
            for bad in (header + body[:4], header + bytes([132, 1, 2, 3]),
                        header + body[:-1], header + body[:-1] + footer,
                        fixture.tga()[:-1] + footer,
                        fixture.tga() + struct.pack("<I", 29) + footer[4:],
                        fixture.tga() + struct.pack("<II", 0, 29) + footer[8:]):
                mask.write_bytes(bad)
                for dry in (True, False):
                    with self.subTest(size=len(bad), dry=dry), self.assertRaisesRegex(ValueError, "TGA в pmha01_slp"):
                        self.build("redrob", dry_run=dry)
                    self.assertFalse(self.dest.exists())
                    self.assertEqual(mask.read_bytes(), bad)
            mask.write_bytes(valid)
            self.build("redrob")
            target = self.override / mask.name
            self.assertEqual(target.read_bytes(), valid)
            app.verify(self.dest, progress=lambda *_: None)
            target.write_bytes(header + bytes([132]) + body[1:] + footer)
            with self.assertRaisesRegex(ValueError, "RLE"):
                app.verify(self.dest, progress=lambda *_: None)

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

    def test_redrob_companion_heads_and_clothing(self):
        source = self.files["redrob"] = self.home / "Crew K1.zip"
        expected = {}
        families = []
        with zipfile.ZipFile(source, "x") as archive:
            for actor in ("cand", "jolee", "juhani", "mission"):
                for part, suffix in (("head", "h"), ("suit", "bb")):
                    family = actor + "_" + part
                    families.append(family)
                    stem = "p_" + actor + suffix
                    texture = stem + "01"
                    mdl, mdx = fixture.triangle(stem, texture)
                    files = {stem + ".mdl": mdl, stem + ".mdx": mdx, texture + ".tpc": fixture.tpc(),
                             texture + ".txi": b"mipmap 1", texture + "_n.tga": fixture.tga(),
                             texture + "_rm.tga": fixture.tga()}
                    for name, data in files.items():
                        archive.writestr("K1/Override/" + name.upper(), data)
                        archive.writestr("KOTOR II/Override/" + name, b"ignored")
                        expected[name] = (family, data)
                        for key in app.INPUTS.keys() - {"redrob"}:
                            self.assertIsNone(app.classify(key, name), (key, name))
                    for name in (texture + "_slp.tga", texture + ".mdl", stem + ".toml",
                                 stem + "d1.tga", stem + ".ncs"):
                        archive.writestr("Override/" + name, b"ignored")
                for ending in ("ba.mdl", "ba.mdx", "ba01.tga"):
                    archive.writestr("Override/p_" + actor + ending, b"ignored")
            for name in ("p_hk47_01.tga", "p_t3m3_01.tga"):
                archive.writestr("Override/" + name, b"ignored")
        self.build("redrob", "party", "dorak")
        app.verify(self.dest, progress=lambda *_: None)
        doc = json.loads((self.dest / app.REPORT).read_text(encoding="utf-8"))
        order = [row["family"] for row in doc["decisions"]]
        self.assertEqual(order[order.index("bastila_suit") + 1:order.index("dorak")], families)
        selected = {row["name"]: (row["family"], (self.override / row["name"]).read_bytes())
                    for row in doc["files"] if row["source"] == "redrob"}
        self.assertEqual(selected, expected)

    def test_citizens_cli_shared_zip(self):
        source = self.home / "NPCs.zip"
        groups = {
            "bith": ("n_bith", ("n_bith01",)),
            "selkath": ("n_selkath", ("n_selkath01", "n_selkath01b", "n_selkath02", "n_selkath03")),
            "dustil_head": ("n_dustilh", ("n_dustilh01",)),
            "yuthura_head": ("n_uthurah", ("n_uthurah",)),
        }
        expected = {"n_repsoldh01.tga": ("redrob", "soldier_head"), "pfbg03.tga": ("gear", "armor")}
        with zipfile.ZipFile(source, "x") as archive:
            archive.writestr("n_repsoldh01.tga", fixture.tga())
            archive.writestr("pfbg03.tga", fixture.tga())
            for family, (model, textures) in groups.items():
                mdl, mdx = fixture.triangle(model, textures[0])
                files = {model + ".mdl": mdl, model + ".mdx": mdx}
                for stem in textures:
                    files[stem + ".txi"] = b"mipmap 1\n"
                    if stem.endswith("b"):
                        files[stem + ".tga"] = fixture.tga()
                    else:
                        files[stem + ".tpc"] = fixture.tpc()
                    for ext in (".tga", ".tpc", ".txi"):
                        self.assertEqual(app.classify("citizens", stem + ext), family)
                for name, blob in files.items():
                    archive.writestr("K1/Override/" + name.upper(), blob)
                    archive.writestr("KOTOR II/Override/" + name, b"ignored")
                    expected[name] = ("citizens", family)
                    for key in app.INPUTS.keys() - {"citizens"}:
                        self.assertIsNone(app.classify(key, name), (key, name))
            for name in ("n_bith_low.mdx", "n_bith01.mdl", "n_bith.tga", "n_bith02.tpc", "n_bith01_n.tga",
                         "n_selkath01cr.tpc", "n_selkath01_b.tga", "n_selkath02b.txi", "n_selkath04.tga",
                         "n_dustilh_low.mdl", "n_dustilh01_slp.tga", "n_dustilh02.tpc", "n_uthurahcr.mdl",
                         "n_uthurah01.tpc", "n_uthurah_rm.tpc", "n_yuthurah.mdl"):
                archive.writestr("K1/Override/" + name, b"ignored")
        with redirect_stdout(io.StringIO()):
            with patch.object(app, "zip_entries", wraps=app.zip_entries) as listing:
                app.main(["--redrob", str(source), "--citizens", str(source), "--gear", str(source),
                          "--out", str(self.dest)])
                listing.assert_called_once()
            other = self.home / "Группы"
            app.main(["--upscale", str(source), "--out", str(other)])
            self.assertEqual((self.dest / app.REPORT).read_bytes(), (other / app.REPORT).read_bytes())
            app.main(["--verify", "--out", str(self.dest)])
        manifest = self.dest / app.REPORT
        doc = json.loads(manifest.read_text(encoding="utf-8"))
        self.assertNotIn("citizens", app.SOURCES)
        self.assertEqual(doc["sources"]["citizens"], dict(app.SOURCES["redrob"], label="Жители планет"))
        self.assertEqual([row["family"] for row in doc["decisions"]], ["soldier_head", *groups, "armor"])
        self.assertEqual({row["name"]: (row["source"], row["family"]) for row in doc["files"]}, expected)
        next(row for row in doc["files"] if row["name"] == "n_uthurah.mdl")["source"] = "redrob"
        manifest.write_text(json.dumps(doc), encoding="utf-8")
        with self.assertRaisesRegex(ValueError, "Недопустимый ресурс"):
            app.verify(self.dest)

    def test_upscale_directory_and_explicit_gear(self):
        src, separate = self.home / "Все группы", self.home / "Броня"
        src.mkdir()
        separate.mkdir()
        args = ["--upscale", str(src), "--out", str(self.dest)]
        for name in ("pmha01.tga", "n_bith01.tga"):
            (src / name).write_bytes(fixture.tga())
        with redirect_stdout(io.StringIO()):
            with self.assertRaisesRegex(ValueError, "нет поддерживаемых файлов"):
                app.main(args)
            self.assertFalse(self.dest.exists())
            (src / "pfbg03.tga").write_bytes(fixture.tga(50))
            (separate / "pfbg03.tga").write_bytes(fixture.tga(80))
            with patch.object(app, "walk", wraps=app.walk) as listing:
                app.main([*args, "--dry-run"])
                listing.assert_called_once_with(src)
            self.assertFalse(self.dest.exists())
            app.main([*args, "--gear", str(separate)])
            self.assertEqual((self.override / "pfbg03.tga").read_bytes(), fixture.tga(80))
            self.assertEqual(len(list(self.override.iterdir())), 3)
            with self.assertRaisesRegex(ValueError, "Не указывай исходники"):
                app.main([*args, "--verify"])

    def test_citizens_independent_paths(self):
        choices = {"redrob": "pmha01.tga", "citizens": "n_selkath01.tga", "gear": "pfbg03.tga"}
        for i, key in enumerate(choices):
            folder = self.files[key] = self.home / key
            folder.mkdir()
            for name in choices.values():
                (folder / name).write_bytes(fixture.tga(50 + i))
        for key, name in choices.items():
            dest = self.home / ("Only " + key)
            app.build({key: self.files[key]}, dest, progress=lambda *_: None)
            self.assertEqual([p.name for p in (dest / "Override").iterdir()], [name])
        self.build(*choices)
        app.verify(self.dest, progress=lambda *_: None)
        for key, name in choices.items():
            self.assertEqual((self.override / name).read_bytes(), (self.files[key] / name).read_bytes())

    def test_citizens_refusals(self):
        source = self.files["citizens"] = self.home / "NPCs.zip"
        mdl, mdx = fixture.triangle("n_selkath", "n_selkath01")
        images = {"n_selkath01.tpc": fixture.tpc(), "n_selkath01b.tga": fixture.tga()}
        wide = struct.pack("<2xB9xHHBB6x", 2, 2, 1, 24, 0)
        for reason, files in [
                ("MDL/MDX", {"n_selkath.mdl": mdl, "n_selkath_low.mdx": mdx}),
                ("лежать рядом", {"n_selkath.mdl": mdl, "other/n_selkath.mdx": mdx}),
                ("TXI", {"n_uthurah.txi": b"mipmap 1"}),
                ("базовая", {"n_selkath01b.tga": fixture.tga(), "n_selkath02.tpc": fixture.tpc()}),
                ("базовая", {"n_selkath01b.tga": fixture.tga(), "other/n_selkath01.tpc": fixture.tpc()}),
                ("модель", {**images, "other/n_selkath.mdl": mdl, "other/n_selkath.mdx": mdx}),
                ("пропорции", {**images, "n_selkath01b.tga": wide})]:
            with self.subTest(reason=reason, names=list(files)):
                with zipfile.ZipFile(source, "w") as archive:
                    for name, data in files.items():
                        archive.writestr(name, data)
                with self.assertRaisesRegex(ValueError, reason):
                    self.build("citizens")
                self.assertFalse(self.dest.exists())

    def test_redrob_companion_parts_are_independent(self):
        folder = self.files["redrob"] = self.home / "Crew"
        folder.mkdir()
        (folder / "P_JoleeH.tga").write_bytes(fixture.tga())
        mdl, mdx = fixture.triangle("p_missionbb")
        (folder / "p_missionbb.mdl").write_bytes(mdl)
        (self.files["party"] / "Override" / "p_missionbb.mdx").write_bytes(mdx)
        with self.assertRaisesRegex(ValueError, "MDL/MDX.*p_missionbb"):
            self.build("redrob", "party", dry_run=True)
        (folder / "p_missionbb.mdx").write_bytes(mdx)
        self.build("redrob")
        app.verify(self.dest, progress=lambda *_: None)
        self.assertEqual({p.name for p in self.override.iterdir()},
                         {"p_joleeh.tga", "p_missionbb.mdl", "p_missionbb.mdx"})

    def test_gear_cli_and_source_isolation(self):
        source = self.home / "Комплект K1.zip"
        weapon = "w_blstrpstl_003"
        files = {
            "pmbc01.tpc": fixture.tpc(), "pmbc01_rm.tga": fixture.tga(),
            "pmbc01_rm.txi": b"mipmap 1", "n_sithsoldier03.tga": fixture.tga(),
            "n_mandalorian01.tpc": fixture.tpc(), "n_mandalorian01_rm.tga": fixture.tga(),
            "n_mandalorian02.tpc": fixture.tpc(), "n_mandalorian02_n.tpc": fixture.tpc(),
            "n_mandalorian03.tpc": fixture.tpc(), "n_mandalorian03.txi": b"mipmap 1",
            "pfbi04.tpc": fixture.tpc(), "pfbi04_n.tga": fixture.tga(),
            "p_hk47_01.tga": fixture.tga(), "c_drdassassin01_n.tpc": fixture.tpc(),
            "c_drdassassin01.tga": fixture.tga(), weapon + ".tpc": fixture.tpc(),
        }
        for stem, texture in (("pmbcm", "pmbc01"), ("pfbil", "pfbi04"), (weapon, weapon), ("p_t3m3", "p_t3m3_01")):
            files[stem + ".mdl"], files[stem + ".mdx"] = fixture.triangle(stem, texture)
        with zipfile.ZipFile(source, "x") as archive:
            for name, blob in files.items():
                archive.writestr("Броня K1/Override/" + name.upper(), blob)
            for folder in ("KOTOR II", "KotOR_2", "swkotor2", "TSLRCM", "TSLPatcher", "tslpatchdata",
                           "The Sith Lords", "old republic II", "Mod Backup", "Uninstall", "variant."):
                archive.writestr(folder + "/PMBC01.tpc", b"ignored")
                archive.writestr(folder + "/N_Mandalorian01.tpc", b"ignored")
            for name in ("p_hK47_01.tga", "p_t3m4_01.tga", "pmbc01_slp.tga", "pmbc01b.tga",
                         "n_mandalorian.mdl", "n_mandalorian.mdx", "n_mandalorian04.tpc",
                         "pfbjl.mdl", "pfbjl.mdx", "pfbj02.tpc", "pfbi05.tpc", "pfbi04_slp.tga",
                         "pmha01.tga", "n_traskh.mdl", "w_lghtsbr_001.mdl", "appearance.2da", "pmbcm.ncs"):
                archive.writestr("Override/" + name, b"ignored")
        with redirect_stdout(io.StringIO()):
            args = ["--gear", str(source), "--out", str(self.dest)]
            app.main(args + ["--dry-run"])
            self.assertFalse(self.dest.exists())
            app.main(args)
            app.main(["--out", str(self.dest), "--verify"])
        self.assertEqual({f.name: f.read_bytes() for f in self.override.iterdir()}, files)
        doc = json.loads((self.dest / app.REPORT).read_text(encoding="utf-8"))
        self.assertEqual(doc["version"], "0.8.0")
        self.assertEqual(doc["sources"], {"gear": dict(label="Броня, оружие, дроиды", author="Свой набор",
                                                        name="Броня, оружие, дроиды", version="local", url="")})
        self.assertEqual({r["family"] for r in doc["files"]}, {"armor", "robes", "weapons", "droids"})
        self.assertEqual([r["family"] for r in doc["decisions"]], ["armor", "robes", "weapons", "droids"])
        self.assertIsNone(app.classify("redrob", "pmbc01.tpc"))

    def test_gear_exact_ranges(self):
        for family, variants in {
            "armor": {"pfbc": 7, "pmbd": 8, "pfbe": 8, "pmbf": 7, "pmbg": 6, "pfbh": 7,
                      "n_sithsoldier": 3, "n_mandalorian": 3},
            "robes": {"pfbi": 4, "pmbi": 4},
            "weapons": {"w_" + name + "_0": limit for name, limit in (
                ("blstrpstl", 5), ("blstrrfl", 5), ("blstrcrbn", 5), ("hvyblstr", 5), ("lngswrd", 5),
                ("rptnblstr", 3), ("shortswrd", 3), ("hvrptbltr", 2), ("vbroswrd", 6), ("vbroshort", 4))},
            "droids": {"p_hk47_": 1, "p_t3m3_": 1, "c_drdprot": 4, "c_drdwar": 5, "c_drdastro": 3,
                       "c_drdprobe": 1, "c_drdsentry": 1, "c_drdassassin": 1},
        }.items():
            for stem, limit in variants.items():
                for n in range(limit + 2):
                    base = f"{stem}{n:02}"
                    with self.subTest(base=base):
                        expected = family if 1 <= n <= limit else None
                        for suffix in (".tga", ".tpc", ".txi", "_rm.tga", "_n.tpc", "_h.tga", "_e.txi"):
                            self.assertEqual(app.classify("gear", base + suffix), expected)
                        self.assertEqual(app.classify("gear", base + ".mdl"), expected if family == "weapons" else None)
        for bad in ("pmbj01.tga", "pmbcl01.tga", "pmbc.mdx", "n_sithsoldr.mdl", "p_hk47.tga",
                    "n_mandalorian.mdl", "n_mandalorian.mdx", "n_mandalorian03.mdx", "n_mandalorian.tpc",
                    "n_mandalorian1.tpc", "n_mandalorian01_slp.tga", "n_mandalorian02_n_h.tpc", "n_mandalore01.tpc",
                    "pmbjm.mdl", "pfbj02_rm.tpc", "pfbix.mdx", "pfbi.mdl", "pmbim01.tga",
                    "pmbim.tpc", "pfbi1.tga", "pmbi01_slp.tga", "pfbi02b.tpc", "pmbi01_n_h.tga",
                    "p_t3m4.mdl", "c_drdwar01_n_h.tga", "w_blstrpstl_01.mdl", "w_shortswrd_001b.tga"):
            self.assertIsNone(app.classify("gear", bad), bad)

    def test_mandalorian_textures_share_folder_and_need_matching_diffuse(self):
        source = self.files["gear"] = self.home / "Mandalorians"
        other = source / "other"
        other.mkdir(parents=True)
        (source / "n_mandalorian01.tpc").write_bytes(fixture.tpc())
        (source / "n_mandalorian03_rm.tga").write_bytes(fixture.tga())
        with self.assertRaisesRegex(ValueError, "базовая текстура n_mandalorian03"):
            self.build("gear", dry_run=True)
        base = other / "n_mandalorian03.tpc"
        base.write_bytes(fixture.tpc())
        with self.assertRaisesRegex(ValueError, "n_mandalorian.*одной папке"):
            self.build("gear", dry_run=True)
        base.rename(source / base.name)
        for path in source.glob("*.*"):
            self.assertEqual(app.gear_resource(path.name), ("armor", "n_mandalorian"))
            self.assertIsNone(app.classify("redrob", path.name))
        self.build("gear")
        app.verify(self.dest, progress=lambda *_: None)
        self.assertEqual({p.name for p in self.override.iterdir()},
                         {"n_mandalorian01.tpc", "n_mandalorian03.tpc", "n_mandalorian03_rm.tga"})

    def test_robe_sizes_share_textures_within_each_set(self):
        source = self.files["gear"] = self.home / "Robes K1"
        files = {}
        for root in ("pfbi", "pmbi"):
            folder = source / root
            folder.mkdir(parents=True)
            parts = {f"{root}0{i}.tpc": fixture.tpc(i) for i in range(1, 5)}
            for size in "sml":
                model = root + size
                parts[model + ".mdl"], parts[model + ".mdx"] = fixture.triangle(model, root + "01")
            for name, data in parts.items():
                self.assertEqual(app.gear_resource(name), ("robes", root))
                self.assertIsNone(app.classify("redrob", name))
                (folder / name).write_bytes(data)
            files.update(parts)
        # A second folder must not supply a different size from another set.
        pair = [source / "pmbi" / ("pmbil." + ext) for ext in ("mdl", "mdx")]
        for path in pair:
            path.rename(source / path.name)
        with self.assertRaisesRegex(ValueError, "pmbi.*одной папке"):
            self.build("gear", dry_run=True)
        for path in pair:
            (source / path.name).rename(path)
        self.build("gear")
        app.verify(self.dest, progress=lambda *_: None)
        self.assertEqual({p.name: p.read_bytes() for p in self.override.iterdir()}, files)

    def test_robe_map_needs_its_own_variant(self):
        source = self.files["gear"] = self.home / "Robes"
        source.mkdir()
        (source / "pmbi01.tpc").write_bytes(fixture.tpc())
        (source / "pfbi02.tpc").write_bytes(fixture.tpc())
        (source / "pmbi02_rm.tga").write_bytes(fixture.tga())
        with self.assertRaisesRegex(ValueError, "базовая текстура pmbi02"):
            self.build("gear")
        self.assertFalse(self.dest.exists())
        (source / "pmbi02.tga").write_bytes(fixture.tga())
        self.build("redrob", "gear")
        app.verify(self.dest, progress=lambda *_: None)
        doc = json.loads((self.dest / app.REPORT).read_text(encoding="utf-8"))
        robes = [r for r in doc["files"] if r["family"] == "robes"]
        self.assertEqual({r["name"] for r in robes}, {p.name for p in source.iterdir()})
        self.assertTrue(all(r["source"] == "gear" for r in robes))

    def test_gear_bundle_with_faces_and_separate_variants(self):
        src = self.home / "K1"
        self.files["gear"] = src
        one, two = src / "one", src / "two"
        one.mkdir(parents=True)
        two.mkdir()
        mdl, mdx = fixture.triangle("pfbds", "pfbd08")
        (one / "pfbds.mdl").write_bytes(mdl)
        with self.assertRaisesRegex(ValueError, "MDL/MDX"):
            self.build("gear")
        (one / "pfbds.mdx").write_bytes(mdx)
        (two / "pfbd08.tga").write_bytes(fixture.tga())
        with self.assertRaisesRegex(ValueError, "одной папке"):
            self.build("gear")
        (two / "pfbd08.tga").rename(one / "pfbd08.tga")
        (two / "c_drdwar05_e.tpc").write_bytes(fixture.tpc())
        with self.assertRaisesRegex(ValueError, "базовая"):
            self.build("gear")
        (two / "c_drdwar05.tpc").write_bytes(fixture.tpc())
        self.build("gear", "trask")
        profiles = self.add_profiles()
        self.assertEqual([p.name for p in profiles.iterdir()], ["n_traskh.toml"])
        app.verify(self.dest)

    def test_gear_skip_selected_root(self):
        for name in ("TSL", "KOTOR-II armor", "Kotor 2.zip", "Armor Backups.zip", ".hidden"):
            with self.subTest(name=name):
                source = self.home / name
                self.files["gear"] = source
                if name.endswith(".zip"):
                    with zipfile.ZipFile(source, "x") as archive:
                        archive.writestr("c_drdwar01.tga", fixture.tga())
                else:
                    source.mkdir()
                    (source / "c_drdwar01.tga").write_bytes(fixture.tga())
                with self.assertRaisesRegex(ValueError, "KOTOR I"):
                    self.build("gear")
                self.assertFalse(self.dest.exists())

    def test_character_variants_match_launcher(self):
        for as_zip in (False, True):
            with self.subTest(as_zip=as_zip):
                source = self.home / ("KOTOR II.zip" if as_zip else "SWKotOR2")
                if as_zip:
                    with zipfile.ZipFile(source, "w") as archive:
                        archive.writestr("PMHA01.tga", fixture.tga())
                else:
                    source.mkdir()
                    (source / "PMHA01.tga").write_bytes(fixture.tga())
                self.files["redrob"] = source
                with self.assertRaisesRegex(ValueError, "KOTOR I"):
                    self.build("redrob")
                self.assertFalse(self.dest.exists())

        self.files["redrob"] = self.home / "Both games.zip"
        with zipfile.ZipFile(self.files["redrob"], "w") as archive:
            for folder in ("Backup 2025", "TSLRCM", "swkotor2", "Sith Lords", "Kotor_II"):
                archive.writestr(folder + "/PMHA01.tga", b"unrelated")
            archive.writestr("K1/PMHA01.tga", fixture.tga())
        self.build("redrob")
        self.assertEqual((self.override / "pmha01.tga").read_bytes(), fixture.tga())

    def test_direct_override_selection(self):
        collection = self.home / "Архив KOTOR II и KOTOR I"

        def make_override(label):
            folder = collection / label / "oVeRRide"
            folder.mkdir(parents=True)
            for name in ("pmha01.tga", "w_blstrpstl_003.tga"):
                (folder / name).write_bytes(fixture.tga())
            return folder

        for label in ("KOTOR II", "KotOR   2", "swkotor2", "The Sith Lords", "Backup 2025"):
            source = make_override(label)
            for key in ("redrob", "gear"):
                with self.subTest(label=label, key=key):
                    self.files[key] = source
                    with self.assertRaisesRegex(ValueError, "KOTOR I"):
                        self.build(key)
                    self.assertFalse(self.dest.exists())

        self.files["redrob"] = self.files["gear"] = make_override("KOTOR I")
        folder = collection / "tslpatchdata" / "Override"
        folder.mkdir(parents=True)
        self.files["trask"] = folder
        for ext, blob in zip(("mdl", "mdx"), fixture.triangle("n_traskh")):
            (folder / ("n_traskh." + ext)).write_bytes(blob)
        self.build("redrob", "gear", "trask")
        for name in ("pmha01.tga", "w_blstrpstl_003.tga", "n_traskh.mdl"):
            self.assertTrue((self.override / name).is_file())

    def test_gear_verify_rejects_relabelled_files(self):
        src = self.home / "Local gear"
        src.mkdir()
        self.files["gear"] = src
        (src / "pfbg03.tga").write_bytes(fixture.tga())
        self.build("gear")
        manifest = self.dest / app.REPORT
        doc = json.loads(manifest.read_text(encoding="utf-8"))
        current = self.override / "pfbg03.tga"
        for name in ("pfbg03.ncs", "pfbg03_slp.tga", "pfbg07.tga", "n_traskh.tga", "p_t3m4_01.tga"):
            with self.subTest(name=name):
                current = current.rename(self.override / name)
                doc["files"][0]["name"] = name
                manifest.write_text(json.dumps(doc), encoding="utf-8")
                with self.assertRaisesRegex(ValueError, "Недопустимый ресурс"):
                    app.verify(self.dest)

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

    def test_launcher_profile_variants(self):
        self.build("trask", "carth")
        self.add_profiles()
        report = self.dest / app.REPORT
        doc = json.loads(report.read_text(encoding="utf-8"))
        rows = [r for r in doc["files"] if r.get("generated")]
        self.assertEqual(len(rows), 2)

        def update(*profiles):
            for row, data in zip(rows, profiles, strict=True):
                (self.dest / row["name"]).write_bytes(data)
                row.update(size=len(data), sha256=hashlib.sha256(data).hexdigest())
            report.write_text(json.dumps(doc), encoding="utf-8")

        speech = b"# Spire Light\n[speech]\ncoarticulation = true\n"
        eyelids = b"# Spire Light\n[eyelids]\ngain = 1.08\nmax_turn = 30.0\n"
        for data in (speech, eyelids, app.FACIAL_SETTINGS):
            update(data, data)
            app.verify(self.dest)
        changed = eyelids.replace(b"1.08", b"1.09")
        for pair in ((speech, eyelids), (app.FACIAL_SETTINGS, speech), (changed, changed)):
            with self.subTest(pair=pair):
                update(*pair)
                with self.assertRaisesRegex(ValueError, "профиль"):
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
