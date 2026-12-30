"""Exercise the chain harness without launching any process or reading game data."""
import json
import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch
import zipfile

import run_chain as c


class ChainTest(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name).resolve()
        self.game = self.root / "K1"
        self.ja = self.root / "JA"
        self.out = self.root / "test"
        for file in (self.game / "chitin.key", self.game / "dialog.tlk",
                     self.ja / "GameData/base/assets0.pk3"):
            file.parent.mkdir(parents=True, exist_ok=True)
            file.touch()
        self.names = {"route_" + chr(97 + i % 26) + chr(97 + i // 26) for i in range(29)}
        self.facts = dict(verb="chain", game="k1", routes=[
            dict(route=name, cached=False, ended="met") for name in sorted(self.names)])
        self.data = {f"data/routes/k1/{name}.route": b"test" for name in self.names}

    def test_isolation(self):
        with patch.dict(os.environ, KJK_SAVES="outside", KJK_SETTINGS="other", KJK_PROFILE="test"):
            path, env = c.prepare(self.out, self.game, self.ja, self.data)
        self.assertNotIn("KJK_PROFILE", env)
        for key in ("KJK_HOME", "KJK_SETTINGS", "KJK_SAVES", "KJK_STORE"):
            self.assertTrue(Path(env[key]).is_relative_to(path))
        self.assertFalse(any(Path(env["KJK_SAVES"]).iterdir()))
        self.assertEqual(len(list(path.rglob("*.route"))), 29)
        self.assertEqual(json.loads(Path(env["KJK_SETTINGS"]).read_bytes())["game.autosave"], "false")
        for target in (self.out, self.game / "bad", self.ja / "bad", c.ROOT / "bad"):
            self.assertRaises(ValueError, c.prepare, target, self.game, self.ja, self.data)

    def test_invalid_archive(self):
        for i, bad in enumerate(("data/routes/k1/../escape.route", "data/routes/k1/chain.flags")):
            archive = self.root / f"{i}.zip"
            with zipfile.ZipFile(archive, "x") as z:
                for name, blob in self.data.items():
                    z.writestr(name, blob)
                z.writestr(bad, b"x")
                z.writestr("data/routes/k1/saves.list", b"x")
            self.assertRaises(ValueError, c.routes, archive)
        self.assertFalse((self.root / "escape.route").exists())

    def test_save_coverage(self):
        saves = self.root / "saves"
        for slot in c.SLOTS:
            (saves / slot).mkdir(parents=True)
            for name in ("save.kjkv", "meta.json"):
                (saves / slot / name).write_bytes(b"synthetic")
        result = c.validate(self.facts, self.names, saves, False)
        self.assertEqual(result, dict(routes_met=29, hybrid=False, slots=19))
        (saves / "k1-18/save.kjkv").write_bytes(b"")
        self.assertRaises(ValueError, c.validate, self.facts, self.names, saves, False)

    def test_route_diagnostics(self):
        doc = dict(verb="playthrough", game="k1", goals=[dict(met=True)] * 3, blocked=0,
                   faults=[], runaways=["test"], aborted=[], gaps={}, missing={"test": 2})
        for i in range(29):
            folder = self.root / str(i)
            folder.mkdir()
            (folder / "facts.json").write_text(json.dumps(doc))
        self.assertRaisesRegex(ValueError, "chain report", c.read_reports, self.root)
        (self.root / "all").mkdir()
        (self.root / "all/facts.json").write_text(json.dumps(self.facts))
        chain, stats = c.read_reports(self.root)
        self.assertEqual(self.facts, chain)
        self.assertEqual(stats, dict(goals=87, faults=0, runaways=29, aborted=0, gaps=0, missing=58))
        for key, bad in (("goals", []), ("goals", [dict(met=1)]), ("blocked", False), ("faults", 0),
                         ("gaps", {"test": True}), ("missing", {"test": -1})):
            self.assertRaises(ValueError, c.counts, {**doc, key: bad})

    def test_require_both_modes(self):
        self.facts["hybrid"] = dict(fights_action=11, fights_classic=9)
        self.assertEqual(c.validate(self.facts, self.names, None, True)["fights_classic"], 9)
        for key in ("fights_classic", "fights_action"):
            for value in (0, True, None, 1.5):
                self.facts["hybrid"][key] = value
                self.assertRaises(ValueError, c.validate, self.facts, self.names, None, True)
            self.facts["hybrid"][key] = 9

    def test_all_routes_required(self):
        for field, value in (("cached", True), ("cached", 0), ("ended", "skipped"),
                             ("ended", "BLOCKED"), ("route", self.facts["routes"][0]["route"])):
            with self.subTest(field=field, value=value):
                facts = dict(self.facts, hybrid=dict(fights_action=2, fights_classic=1))
                facts["routes"] = [*self.facts["routes"][:-1], dict(self.facts["routes"][-1], **{field:value})]
                self.assertRaisesRegex(ValueError, "routes", c.validate, facts, self.names, None, True)


if __name__ == "__main__":
    unittest.main()
