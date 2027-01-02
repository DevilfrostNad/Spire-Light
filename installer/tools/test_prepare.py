"""Standalone offline tests. All output and mock archives live in a temporary tree."""
from contextlib import redirect_stderr, redirect_stdout
import io
import json
from pathlib import Path
import struct
import tempfile
import unittest
from unittest.mock import patch
import zipfile

import prepare


class Embed(unittest.TestCase):
    def setUp(self):
        self.home = Path(self.enterContext(tempfile.TemporaryDirectory())).resolve()
        self.assets = self.home / "installer" / "assets"
        self.assets.mkdir(parents=True)
        self.note = self.assets / "info.txt"
        self.note.write_bytes(b"keep")
        self.enterContext(patch.object(prepare, "INSTALLER", self.assets.parent))
        self.enterContext(patch.object(prepare, "ROOT", self.home))
        packs = {}
        for name, (relative, _) in prepare.PACKS.items():
            src = self.home / relative
            src.parent.mkdir(parents=True, exist_ok=True)
            with zipfile.ZipFile(src, "x") as archive:
                archive.writestr("mod.toml", name)
            packs[name] = (relative, prepare.engine.sha(src))
        self.enterContext(patch.object(prepare, "PACKS", packs))
        # A non-executable DOS/PE header sufficient for the architecture check.
        exe = bytearray(128)
        exe[:2] = b"MZ"
        struct.pack_into("<I", exe, 60, 80)
        exe[80:86] = b"PE\0\0\x64\x86"
        exe[104:106] = b"\x0b\x02"
        self.stage = self.home / "stage"
        self.stage.mkdir()
        (self.stage / "kjk.exe").write_bytes(exe)
        for name in prepare.engine.FILES[1:-1]:
            (self.stage / name).write_bytes(b"notice")
        self.zip = self.home / "patched.zip"
        prepare.engine.pack(self.stage, self.zip)

    def cli(self, *args):
        with redirect_stdout(io.StringIO()) as output, redirect_stderr(io.StringIO()):
            prepare.main(list(map(str, args)))
        return json.loads(output.getvalue())

    def rewritten(self, name, data):
        out = self.home / "altered.zip"
        with zipfile.ZipFile(self.zip) as src, zipfile.ZipFile(out, "w") as dst:
            for member in src.namelist():
                if member != name:
                    dst.writestr(member, src.read(member))
            if data is not None:
                dst.writestr(name, data)
        return out

    def test_exact_inputs_and_reproducibility(self):
        first = self.cli("--engine", self.zip, "--sha256", prepare.engine.sha(self.zip))
        meta = (self.assets / "hashes.json").read_bytes()
        self.assertEqual(first, json.loads(meta))
        self.assertEqual(set(first), {"engine.zip", "full.zip", "lite.zip", "haze.zip"})
        self.assertEqual(set(f.name for f in self.assets.iterdir()),
                         set(first) | {"hashes.json", "info.txt"})
        for name, digest in first.items():
            self.assertEqual(prepare.engine.sha(self.assets / name), digest)
        self.cli("--engine", self.zip, "--sha256", prepare.engine.sha(self.zip))
        self.assertEqual((self.assets / "hashes.json").read_bytes(), meta)
        self.assertEqual(self.note.read_bytes(), b"keep")

    def test_standard_pinned_release(self):
        player = self.home / "standard.zip"
        with zipfile.ZipFile(player, "x") as dst:
            dst.write(self.stage / "kjk.exe", "kjk-v0.26.1-windows-x86_64/kjk.exe")
        with self.assertRaisesRegex(ValueError, "SHA-256"):
            self.cli("--standard", player)
        with patch.object(prepare, "STANDARD_SHA", prepare.engine.sha(player)):
            self.assertEqual(self.cli("--standard", player)["engine.zip"], prepare.engine.sha(player))

    def test_reject_invalid_mode(self):
        for args in ([], ["--engine", self.zip], ["--standard", self.zip, "--sha256", "0" * 64],
                     ["--engine", self.zip, "--standard", self.zip, "--sha256", "0" * 64]):
            with self.subTest(args=args), self.assertRaises(SystemExit):
                self.cli(*args)
        with self.assertRaisesRegex(ValueError, "SHA-256"):
            self.cli("--engine", self.zip, "--sha256", "bogus")

    def test_keep_existing_assets_on_checksum_error(self):
        old = self.assets / "engine.zip"
        old.write_bytes(b"still here")
        with self.assertRaisesRegex(ValueError, "engine.zip"):
            self.cli("--engine", self.zip, "--sha256", "0" * 64)
        for name, (relative, _) in prepare.PACKS.items():
            file = self.home / relative
            original = file.read_bytes()
            file.write_bytes(b"modified")
            with self.subTest(name=name), self.assertRaisesRegex(ValueError, name):
                self.cli("--engine", self.zip, "--sha256", prepare.engine.sha(self.zip))
            file.write_bytes(original)
        self.assertEqual(old.read_bytes(), b"still here")
        self.assertFalse((self.assets / "hashes.json").exists())
        self.assertFalse(list(self.assets.parent.glob(".spire-embed-*")))

    def test_reject_invalid_engine_contents_even_with_correct_outer_digest(self):
        for name, data in [("../extra.dll", b"x"), ("LICENSE.txt", None), ("NOTICE.txt", b""),
                           ("kjk.exe", b"not PE"), ("kjk.exe", (self.stage / "kjk.exe").read_bytes() + b"x")]:
            altered = self.rewritten(name, data)
            with self.subTest(name=name), self.assertRaises(ValueError):
                self.cli("--engine", altered, "--sha256", prepare.engine.sha(altered))
        self.assertEqual(list(self.assets.iterdir()), [self.note])

    def test_development_and_preview_schemas_are_distinct(self):
        filename = "SPIRE-ENGINE.json"
        current = json.loads((self.stage / filename).read_bytes())
        legacy = dict(current, spire="1.2.0")
        del legacy["edges_sha256"]
        old = self.rewritten(filename, json.dumps(legacy))
        self.cli("--engine", old, "--sha256", prepare.engine.sha(old))
        for mixed in (dict(legacy, spire=current["spire"]), dict(current, spire="1.2.0")):
            bad = self.rewritten(filename, json.dumps(mixed))
            with self.assertRaisesRegex(ValueError, "metadata"):
                self.cli("--engine", bad, "--sha256", prepare.engine.sha(bad))

    def test_combined_requires_exact_patches_per_version(self):
        archive = self.home / "combined.zip"
        prepare.engine.pack(self.stage, archive, combined=True)
        self.cli("--engine", archive, "--sha256", prepare.engine.sha(archive))
        name = "SPIRE-ENGINE.json"
        doc = json.loads((self.stage / name).read_bytes())
        self.assertEqual(doc["spire"], "1.3.0-dev.16")
        people = dict(doc, spire="1.3.0-dev.15")
        del people["stock_gear_sha256"]
        old = self.rewritten(name, json.dumps(people))
        self.cli("--engine", old, "--sha256", prepare.engine.sha(old))
        heads = dict(people, spire="1.3.0-dev.14")
        del heads["stock_people_sha256"]
        old = self.rewritten(name, json.dumps(heads))
        self.cli("--engine", old, "--sha256", prepare.engine.sha(old))
        arrows = dict(heads, spire="1.3.0-dev.13")
        del arrows["stock_heads_sha256"]
        old = self.rewritten(name, json.dumps(arrows))
        self.cli("--engine", old, "--sha256", prepare.engine.sha(old))
        tap = dict(arrows, spire="1.3.0-dev.12")
        del tap["arrows_sha256"]
        old = self.rewritten(name, json.dumps(tap))
        self.cli("--engine", old, "--sha256", prepare.engine.sha(old))
        pair = dict(tap, spire="1.3.0-dev.11")
        del pair["tap_sha256"]
        old = self.rewritten(name, json.dumps(pair))
        self.cli("--engine", old, "--sha256", prepare.engine.sha(old))
        swap = dict(pair, spire="1.3.0-dev.10")
        del swap["pair_sha256"]
        old = self.rewritten(name, json.dumps(swap))
        self.cli("--engine", old, "--sha256", prepare.engine.sha(old))
        container = dict(swap, spire="1.3.0-dev.9")
        del container["swap_sha256"]
        old = self.rewritten(name, json.dumps(container))
        self.cli("--engine", old, "--sha256", prepare.engine.sha(old))
        labels = dict(container, spire="1.3.0-dev.8")
        del labels["container_sha256"]
        old = self.rewritten(name, json.dumps(labels))
        self.cli("--engine", old, "--sha256", prepare.engine.sha(old))
        equipment = dict(labels, spire="1.3.0-dev.7")
        del equipment["labels_sha256"]
        old = self.rewritten(name, json.dumps(equipment))
        self.cli("--engine", old, "--sha256", prepare.engine.sha(old))
        voice = dict(equipment, spire="1.3.0-dev.6")
        del voice["equipment_sha256"]
        old = self.rewritten(name, json.dumps(voice))
        self.cli("--engine", old, "--sha256", prepare.engine.sha(old))
        progress = dict(voice, spire="1.3.0-dev.5")
        del progress["voice_cache_sha256"]
        old = self.rewritten(name, json.dumps(progress))
        self.cli("--engine", old, "--sha256", prepare.engine.sha(old))
        guard = dict(progress, spire="1.3.0-dev.4")
        del guard["progress_sha256"]
        old = self.rewritten(name, json.dumps(guard))
        self.cli("--engine", old, "--sha256", prepare.engine.sha(old))
        controls = dict(guard, spire="1.3.0-dev.3")
        del controls["guard_sha256"]
        old = self.rewritten(name, json.dumps(controls))
        self.cli("--engine", old, "--sha256", prepare.engine.sha(old))
        prior = dict(controls, spire="1.3.0-dev.2")
        del prior["controls_sha256"]
        old = self.rewritten(name, json.dumps(prior))
        self.cli("--engine", old, "--sha256", prepare.engine.sha(old))
        for mixed in (dict(doc, spire=people["spire"]), dict(people, spire=doc["spire"]),
                      dict(people, spire=heads["spire"]), dict(heads, spire=people["spire"]),
                      dict(doc, spire=heads["spire"]), dict(heads, spire=doc["spire"]),
                      dict(heads, spire=arrows["spire"]), dict(arrows, spire=heads["spire"]),
                      dict(doc, spire=arrows["spire"]), dict(arrows, spire=doc["spire"]),
                      dict(doc, spire=tap["spire"]), dict(tap, spire=doc["spire"]),
                      dict(doc, spire=pair["spire"]), dict(pair, spire=doc["spire"]),
                      dict(doc, spire=swap["spire"]), dict(swap, spire=doc["spire"]),
                      dict(doc, spire=container["spire"]), dict(container, spire=doc["spire"]),
                      dict(doc, spire=labels["spire"]), dict(labels, spire=doc["spire"]),
                      dict(doc, spire=equipment["spire"]), dict(equipment, spire=doc["spire"]),
                      dict(doc, spire=voice["spire"]), dict(voice, spire=doc["spire"]),
                      dict(doc, spire=progress["spire"]), dict(progress, spire=doc["spire"]),
                      dict(doc, spire=guard["spire"]), dict(guard, spire=doc["spire"]),
                      dict(doc, spire=prior["spire"]), dict(prior, spire=doc["spire"]),
                      dict(doc, spire=controls["spire"]), dict(controls, spire=doc["spire"])):
            bad = self.rewritten(name, json.dumps(mixed))
            with self.assertRaisesRegex(ValueError, "metadata"):
                self.cli("--engine", bad, "--sha256", prepare.engine.sha(bad))
        for key in ("photo_sha256", "controls_sha256", "guard_sha256", "progress_sha256", "voice_cache_sha256",
                    "equipment_sha256", "labels_sha256", "container_sha256", "swap_sha256", "pair_sha256", "tap_sha256",
                    "arrows_sha256", "stock_heads_sha256", "stock_people_sha256", "stock_gear_sha256",
                    "speech_sha256", "edges_sha256", "spire"):
            for changed in ({k: v for k, v in doc.items() if k != key}, {**doc, key: "invalid"}):
                bad = self.rewritten(name, json.dumps(changed))
                with self.subTest(key=key), self.assertRaisesRegex(ValueError, "metadata"):
                    self.cli("--engine", bad, "--sha256", prepare.engine.sha(bad))

    def test_catalog_requires_exact_gear_and_clip_patches(self):
        archive = self.home / "catalog.zip"
        prepare.engine.pack(self.stage, archive, combined=True, clips=True)
        self.cli("--engine", archive, "--sha256", prepare.engine.sha(archive))
        name = "SPIRE-ENGINE.json"
        doc = json.loads((self.stage / name).read_bytes())
        self.assertEqual(doc["spire"], "1.3.0-dev.17")
        for key in ("clip_catalog_sha256", "stock_gear_sha256", "stock_people_sha256", "stock_heads_sha256"):
            for changed in ({k: v for k, v in doc.items() if k != key}, {**doc, key: "invalid"}):
                bad = self.rewritten(name, json.dumps(changed))
                with self.subTest(key=key), self.assertRaisesRegex(ValueError, "metadata"):
                    self.cli("--engine", bad, "--sha256", prepare.engine.sha(bad))
        for mixed in (dict(doc, spire="1.3.0-dev.16"),
                      dict(doc, spire="1.3.0-dev.18", transitions_sha256=prepare.engine.TRANSITIONS_SHA)):
            bad = self.rewritten(name, json.dumps(mixed))
            with self.assertRaisesRegex(ValueError, "metadata"):
                self.cli("--engine", bad, "--sha256", prepare.engine.sha(bad))

    def test_verify_every_manifest_field(self):
        filename = "SPIRE-ENGINE.json"
        payload = json.loads((self.stage / filename).read_bytes())
        for field in payload:
            modified = json.dumps({**payload, field: "invalid"})
            altered = self.rewritten(filename, modified)
            with self.subTest(field=field), self.assertRaisesRegex(ValueError, "metadata"):
                self.cli("--engine", altered, "--sha256", prepare.engine.sha(altered))


if __name__ == "__main__":
    unittest.main()
