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

    def test_cross_check_combat(self):
        row = dict.fromkeys(c.HYBRID_COUNTS, 0)
        doc = dict(verb="playthrough", game="k1", goals=[dict(met=True)], blocked=0,
                   faults=[], runaways=[], aborted=[], gaps={}, missing={})
        for i in range(29):
            dest = self.root / str(i)
            dest.mkdir()
            (dest / "facts.json").write_text(json.dumps({**doc, "hybrid": row}))
        summary = self.root / "all" / "facts.json"
        summary.parent.mkdir()
        summary.write_text(json.dumps({**self.facts, "hybrid": row}))
        c.read_reports(self.root)
        one = self.root / "1" / "facts.json"
        one.write_text(json.dumps({**doc, "hybrid": dict(row, classic_steps=1)}))
        self.assertRaisesRegex(ValueError, "totals differ", c.read_reports, self.root)
        one.write_text(json.dumps(doc))
        self.assertRaisesRegex(ValueError, "every route", c.read_reports, self.root)
        for key in c.HYBRID_COUNTS:
            for bad in (-1, True, 0.5):
                self.assertRaises(ValueError, c.combat_counts, {**row, key: bad})
        for key in ("fights", "mid_fight_switches", "classic_clicks_given_up"):
            self.assertRaises(ValueError, c.combat_counts, {**row, key: 1})

    def test_angle_coverage(self):
        logs = self.root / "batch"
        logs.mkdir()
        names = {"one", "two"}
        check = lambda: c.approach_counts(self.root, names)
        (logs / "one.log").write_bytes(b"other\n")
        row = b"spire-qa approach ms=16 actor=0 foe=42 angle=-8\n"
        self.assertRaises(ValueError, check)
        second = logs / "two.log"
        for bad in (b"", row.replace(b"16", b"17"), row.replace(b"-8", b"10"), row.strip() + row):
            second.write_bytes(bad)
            self.assertRaises(ValueError, check)
        second.write_bytes(row * 2 + row.replace(b"-8", b"0"))
        self.assertEqual(check(), {"two": {"-8": 2, "0": 1}})
        duplicate = self.root / "more"
        duplicate.mkdir()
        (duplicate / "two.log").write_bytes(row)
        self.assertRaises(ValueError, check)

    def test_require_both_modes(self):
        counts = dict.fromkeys(c.HYBRID_COUNTS, 1)
        counts.update(fights=20, fights_action=11, fights_classic=9)
        self.facts["hybrid"] = counts
        self.assertEqual(c.validate(self.facts, self.names, None, True)["fights_classic"], 9)
        for key in ("fights_classic", "fights_action", "mid_fight_switches", "mode_switches",
                    "action_steps", "classic_steps"):
            changed = {**counts, key: 0}
            changed["fights"] = changed["fights_classic"] + changed["fights_action"]
            self.facts["hybrid"] = changed
            self.assertRaisesRegex(ValueError, "both combat", c.validate, self.facts, self.names, None, True)

    def test_all_routes_required(self):
        for field, value in (("cached", True), ("cached", 0), ("ended", "skipped"),
                             ("ended", "BLOCKED"), ("route", self.facts["routes"][0]["route"])):
            with self.subTest(field=field, value=value):
                facts = dict(self.facts, hybrid=dict(fights_action=2, fights_classic=1))
                facts["routes"] = [*self.facts["routes"][:-1], dict(self.facts["routes"][-1], **{field:value})]
                self.assertRaisesRegex(ValueError, "routes", c.validate, facts, self.names, None, True)


if __name__ == "__main__":
    unittest.main()
