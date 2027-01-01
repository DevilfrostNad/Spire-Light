"""Synthetic dark finale clocks and checkpoint identities."""
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

from check_horde import POINTS, hit_spans, inspect, prefix_check, script_delta, value, write_summary


class HordeTest(unittest.TestCase):
    def setUp(self):
        self.home = Path(self.enterContext(tempfile.TemporaryDirectory()))
        saves = self.home / "kjk-artifacts/checkpoints/k1-hybrid"
        saves.mkdir(parents=True)
        self.data = dict(game="k1", verb="playthrough", git="test", goals=[{}] * 38,
                         globals={"K_STA_HORDE": 2})
        self.dirs = []
        self.reports = []
        for n, label, stage in POINTS:
            folder = self.home / str(n)
            self.dirs.append(folder)
            tick = n * 8
            self.data["goals"][n-1] = dict(goal=f"save dk_sf_{label}", module=stage,
                                           met=True, ended_ms=tick)
            route = "kjk-artifacts/runs/20261231-123456-12/facts.json"
            target = folder / route
            target.parent.mkdir(parents=True)
            self.reports.append(target)
            (folder / "check.log").write_text("facts: " + route + "\n", encoding="utf-8")
            (folder / "start.kjkv").write_bytes(label.encode())
            (saves / f"dk_sf_{label}.kjkv").write_bytes(label.encode())
            state = {} if n == 7 else {"K_STA_HORDE": 2, "private": 3}
            report = dict(game="k1", verb="playthrough", git="test", module="@start.kjkv",
                          goals=[dict(goal="wait 0s", met=True, module=stage, started_ms=tick, ended_ms=tick)],
                          ms=tick, runs={}, missing={}, faults=[], gaps={}, aborted=[], runaways=[],
                          blocked=0, fights=[], hybrid=dict(classic_steps=0, action_steps=0), globals=state)
            target.write_text(json.dumps(report), encoding="utf-8")

    def test_only_selected_number_is_reported(self):
        report = inspect(self.home, self.data, self.dirs)
        self.assertEqual([v["horde"] for v in report["checkpoints"]], [None, 2, 2, 2, 2])
        self.assertEqual(report["final"], 2)
        self.assertNotIn("private", str(report))
        self.assertNotIn(str(self.home), str(report))
        self.assertEqual(value({"globals": {"K_STA_HORDE": 0}}), 0)
        for bad in (None, True, 128, -129, "0"):
            self.assertRaises(ValueError, value, {"globals": {"K_STA_HORDE": bad}})

    def test_reject_unrelated_save_or_marker(self):
        self.assertRaises(ValueError, inspect, self.home, self.data, self.dirs[::-1])
        self.assertRaises(ValueError, inspect, self.home, self.data, self.dirs[:-1])
        self.data["goals"][6]["goal"] = "save ../other"
        self.assertRaises(ValueError, inspect, self.home, self.data, self.dirs)

    def test_prefix_rejects_drift_and_reports_partial_fight(self):
        prefix = self.home / "prefix"
        for root in (self.home, prefix):
            folder = root / "kjk-artifacts/checkpoints/k1-hybrid"
            folder.mkdir(parents=True, exist_ok=True)
            (root / "start.kjkv").write_bytes(b"same")
            for name in ("landed", "deck2", "command"):
                (folder / f"dk_sf_{name}.kjkv").write_bytes(name.encode())
        self.data["goals"][10] = dict(met=True, goal="use test", module="sta_m45ac", ended_ms=512)
        self.data["fights"] = [dict(at_s=0.1), dict(at_s=0.5, count=3), dict(at_s=0.6)]
        short = dict(self.data, goals=self.data["goals"][:11], ms=520,
                     fights=[dict(at_s=0.1), dict(at_s=0.5, count=2)])
        events = [(8, True), (512, False)]
        args = (self.home, self.data, events, prefix, "skip", 8)
        with patch("check_horde.replay", return_value=(short, events[:1], [])):
            self.assertTrue(prefix_check(*args)["different_last_fight"])
            short["ms"] += 8
            self.assertRaises(ValueError, prefix_check, *args)
            short["ms"] -= 8
            first = short["fights"].pop(0)
            self.assertRaises(ValueError, prefix_check, *args)
            short["fights"].insert(0, first)
            short["fights"][0]["at_s"] = 0.2
            self.assertRaises(ValueError, prefix_check, *args)
        with patch("check_horde.replay", return_value=(short, events, [])):
            self.assertRaisesRegex(ValueError, "request history", prefix_check, *args)

    def test_command_deck_hit_timing(self):
        def row(at, span):
            return dict(at_s=at, kjk=dict(seconds=span))
        initial = row(12629.328125, 37.144001)
        short = dict(fights=[initial, row(12683.3515625, 37.112)])
        full = dict(fights=[initial, row(12683.3515625, 59.632)])
        self.assertEqual(hit_spans(full, short, 12592816, 12721832), [
            dict(first_ms=36512, last_ms=73656, full_last_ms=73656),
            dict(first_ms=90536, last_ms=127648, full_last_ms=150168)])
        for bad in (row(12683.3515625, 40), row(12683.355, 1), row(12683.3515625, -1),
                    row(False, 1), row(12683.3515625, float("nan"))):
            self.assertRaises(ValueError, hit_spans, full, dict(fights=[initial, bad]), 12592816, 12721832)
        changed = dict(fights=[row(12629.328125, 37.136)])
        self.assertRaisesRegex(ValueError, "completed hit group", hit_spans, full, changed,
                              12592816, 12721832)

    def test_write_history_distinguishes_assignments_from_changes(self):
        report = dict(stop_ms=520, horde=1, interval=dict(
            start_ms=80, duration_ms=432, horde_at_entry=9,
            calls=dict(k_psta_spawnhb2=15, k_sta_spawnstart=3, k_sta_spawnreset=19)))
        lines = [
            "private local path",
            "spire-horde ms=80 script=start actor=seat old=9 new=0",
            "spire-horde ms=80 script=reset actor=outside old=0 new=0",
            "spire-horde ms=512 script=heartbeat actor=none old=0 new=1",
            "playthrough: 11 goals, 11 met, 0 blocked; 0.5 s of play; faults 0, "
            "runaways 0, aborted 0, gaps 0, missing scripts 0",
        ]
        data = write_summary(lines, report)
        self.assertEqual((data["assignments"], data["changes"]), (3, 2))
        self.assertEqual(data["events"][-1]["elapsed_ms"], 432)
        self.assertNotIn("private", str(data))
        for bad in (lines[2:], lines[:-1], lines[:-2] + lines[-1:], lines + lines[1:2], lines + lines):
            self.assertRaises(ValueError, write_summary, bad, report)
        for part in ("11 goals", "11 met"):
            self.assertRaisesRegex(ValueError, "goal count", write_summary,
                                   lines[:-1] + [lines[-1].replace(part, "10" + part[2:])], report)
        for before, after in (("ms=512", "ms=519"), ("ms=512", "ms=528"), ("ms=512", "ms=72"),
                              ("old=0", "old=2"), ("old=0", "old=unset"), ("new=1", "new=128"),
                              ("new=1", "new=0"), ("actor=none", "actor=name")):
            edited = lines.copy()
            edited[-2] = lines[-2].replace(before, after)
            self.assertRaises(ValueError, write_summary, edited, report)
        report["interval"]["calls"]["k_sta_spawnreset"] = 0
        self.assertRaisesRegex(ValueError, "script calls", write_summary, lines, report)

    def test_selects_only_spawn_calls_and_checks_all_totals(self):
        def counters(n, h):
            return {"runs": {"other": n, "k_sta_spawnreset": n, "k_psta_spawnhb2": h}}
        entry, stop, full = counters(26, 0), counters(45, 15), counters(91, 127)
        calls = script_delta(entry, stop, full)
        self.assertEqual(calls, dict(k_psta_spawnhb2=15, k_sta_spawnstart=0,
                                     k_sta_spawnreset=19, k_sta_spawnstop=0))
        for bad in (-1, 25, 92, 0.1, "45", True):
            stop["runs"]["other"] = bad
            self.assertRaises(ValueError, script_delta, entry, stop, full)
        self.assertRaises(ValueError, script_delta, entry, counters(45, 0), full)
        self.assertRaises(ValueError, script_delta, counters(26, 1), counters(45, 15), full)

    def test_entry_checks_clock_fights_and_interaction(self):
        origin, first, last = self.home, self.home / "first", self.home / "last"
        for root in (origin, first, last):
            folder = root / "kjk-artifacts/checkpoints/k1-hybrid"
            folder.mkdir(parents=True, exist_ok=True)
            (root / "start.kjkv").write_bytes(b"same")
            for name in ("landed", "deck2", "command"):
                (folder / f"dk_sf_{name}.kjkv").write_bytes(name.encode())
        self.data.update(fights=[dict(at_s=0.072, hits=1)], runs={"k_psta_spawnhb2": 127})
        self.data["goals"][10] = dict(met=True, goal="use sta45c_medium1", module="sta_m45ac",
                                      started_ms=80, ended_ms=512)
        stop = dict(self.data, goals=self.data["goals"][:11], ms=520, runs={"k_psta_spawnhb2": 15})
        start = dict(self.data, goals=self.data["goals"][:10], ms=80, runs={}, globals={"K_STA_HORDE": 9})
        events = [(8, True), (80, False), (120, True), (512, False)]
        args = (origin, self.data, events, last, "6000", 8, first)

        def fake(path, *_):
            if path == first.resolve():
                return start, events[:1], []
            return stop, events[:3], []

        with patch("check_horde.replay", side_effect=fake):
            data = prefix_check(*args)["interval"]
            self.assertEqual(data["duration_ms"], 432)
            self.assertEqual(data["horde_at_entry"], 9)
            self.assertEqual(data["medpac"], dict(attempts=2, sent=1))
            for bad in (dict(ms=88), dict(fights=[dict(at_s=0.072, hits=2)]), dict(globals={}),
                        dict(blocked=1), dict(game="k2")):
                original = start
                start = start | bad
                self.assertRaises(ValueError, prefix_check, *args)
                start = original
            self.data["goals"][10]["goal"] = "use wrong"
            self.assertRaises(ValueError, prefix_check, *args)
            self.data["goals"][10].update(goal="use sta45c_medium1", started_ms=88)
            self.assertRaises(ValueError, prefix_check, *args)

    def test_no_activity_or_time_drift(self):
        target = self.reports[2]
        data = json.loads(target.read_bytes())
        for edit in (dict(ms=data["ms"]+8), dict(runs={"example": 1}), dict(git="other"),
                     dict(faults=["error"]), dict(hybrid=dict(classic_steps=0, action_steps=1)),
                     dict(goals=[dict(data["goals"][0], module="other")])):
            with self.subTest(edit=edit):
                target.write_text(json.dumps(data | edit), encoding="utf-8")
                self.assertRaises(ValueError, inspect, self.home, self.data, self.dirs)


if __name__ == "__main__":
    unittest.main()
