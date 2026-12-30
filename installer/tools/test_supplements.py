"""Offline release checks for the two optional K1 look packs."""

from decimal import Decimal
from pathlib import Path
import subprocess
import sys
import tempfile
import tomllib
import unittest
import zipfile


INSTALLER = Path(__file__).resolve().parents[1]
DIST = INSTALLER.parent / "dist"


def read_toml(archive, name):
    return tomllib.loads(archive.read(name).decode("utf-8"), parse_float=Decimal)


class Supplements(unittest.TestCase):
    def setUp(self):
        self.home = Path(self.enterContext(tempfile.TemporaryDirectory()))
        self.out = self.build("первый выпуск")

    def build(self, folder):
        out = self.home / folder
        subprocess.run(
            [sys.executable, "-B", "supplements/package.py", "--out", str(out)],
            cwd=INSTALLER, check=True, stdout=subprocess.PIPE,
        )
        return out

    def test_reproducible_catalog_zip_files(self):
        other = self.build("another")
        ids = {"sl-panels": "Мягкая подсветка", "sl-hills": "Дальние холмы"}
        self.assertEqual({p.name for p in self.out.iterdir()}, {f"{i}-1.0.0.zip" for i in ids})
        for mod_id, title in ids.items():
            name = f"{mod_id}-1.0.0.zip"
            self.assertEqual((self.out / name).read_bytes(), (other / name).read_bytes())
            with zipfile.ZipFile(self.out / name) as package:
                meta = read_toml(package, "mod.toml")
                mod = meta["mod"]
                self.assertEqual((mod["id"], mod["name"], mod["version"]), (mod_id, title, "1.0.0"))
                self.assertEqual((mod["game"], mod["tier"], mod["engine_api"]), ("k1", 1, "0.4"))
                self.assertEqual(meta["capabilities"], {"assets": True})
                self.assertIsNone(package.testzip())

    def test_only_three_instrument_groups_per_deck_change(self):
        decks = ["looks/end_m01aa.toml", "looks/end_m01ab.toml"]
        with (zipfile.ZipFile(self.out / "sl-panels-1.0.0.zip") as pack,
              zipfile.ZipFile(DIST / "0.2.0/Spire-Light-Full-0.2.0.zip") as base):
            self.assertCountEqual(pack.namelist(), ["mod.toml", *decks])
            self.assertEqual(read_toml(pack, "mod.toml")["requires"]["mods"], ["spire-light-full"])
            for name in decks:
                expected = read_toml(base, name)
                for panel in ("lhr_panl01", "lhr_panl02", "lhr_panl03"):
                    expected["texture"][panel]["emissive_strength"] *= Decimal("0.85")
                self.assertEqual(read_toml(pack, name), expected)

    def test_only_distance_and_opacity_change_at_the_enclave(self):
        name = "looks/danm14aa.toml"
        with (zipfile.ZipFile(self.out / "sl-hills-1.0.0.zip") as pack,
              zipfile.ZipFile(DIST / "0.4.0/Spire-Light-Dantooine-Haze-0.4.0.zip") as base):
            self.assertCountEqual(pack.namelist(), ["mod.toml", name])
            self.assertEqual(read_toml(pack, "mod.toml")["order"]["optional_after"],
                             ["spire-light-dantooine-haze"])
            expected = read_toml(base, name)
            expected["sky_haze"].update(start=Decimal("38.0"), density=Decimal("0.0032"),
                                        most=Decimal("0.14"))
            self.assertEqual(read_toml(pack, name), expected)


if __name__ == "__main__":
    unittest.main()
