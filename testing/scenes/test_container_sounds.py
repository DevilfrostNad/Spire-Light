from io import BytesIO
from pathlib import Path
import tempfile
import tomllib
import unittest
import zipfile

import container_sounds as sounds


class ContainerPackTest(unittest.TestCase):
    def test_only_two_k1_record_fields_and_no_assets(self):
        data = sounds.archive()
        self.assertEqual(data, sounds.archive())
        with zipfile.ZipFile(BytesIO(data)) as archive:
            self.assertEqual(archive.namelist(), ["mod.toml", "records/containers.rec.toml"])
            manifest = tomllib.loads(archive.read("mod.toml").decode())
            self.assertEqual(manifest["mod"]["id"], "sl-container-sounds")
            self.assertEqual(manifest["mod"]["game"], "k1")
            self.assertEqual(manifest["mod"]["tier"], 1)
            self.assertEqual(manifest["capabilities"], {"records": True})
            self.assertEqual(tomllib.loads(archive.read("records/containers.rec.toml").decode()), {
                "records": [
                    {"record": "k1:2da/placeableobjsnds/plc_plstccrt", "fields": {"locked": "pl_plastic_lock"}},
                    {"record": "k1:2da/placeableobjsnds/plc_lockerlg", "fields": {"closed": "pl_lockrlg_close"}},
                ]
            })

    def test_output_is_new_and_reproducible(self):
        with tempfile.TemporaryDirectory() as tmp:
            out = Path(tmp) / "fix.zip"
            digest = sounds.save(out)
            self.assertEqual(digest, "a9a8586982e358163d511cab59d84d3a972eaf26430aff182a54cdcee213d2ab")
            with self.assertRaises(FileExistsError):
                sounds.save(out)
            self.assertEqual(out.read_bytes(), sounds.archive())
            with self.assertRaises(ValueError):
                sounds.save(out.with_suffix(".wav"))


if __name__ == "__main__":
    unittest.main()
