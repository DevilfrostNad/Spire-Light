"""Synthetic command edges and QA reports. No player or game assets required."""
import json
from pathlib import Path
import tempfile
import unittest

from check_pace import comparison, interval, requests
from test_compare_routes import route
from test_round_check import FINISH, trace


def edge(ms, sent=True, policy="3000", start=512):
    return f"spire-medpac ms={ms} policy={policy} from={start} sent={str(sent).lower()}"


def run(root, policy, start):
    root.mkdir()
    (root / "start.kjkv").write_bytes(b"synthetic-checkpoint")
    sub = "kjk-artifacts/runs/20260102-121212-42/facts.json"
    target = root / sub
    target.parent.mkdir(parents=True)
    data = route()
    data.update(ms=6200, missing={"private": 1}, wall_ms=start)
    data["hybrid"].update(classic_clicks=1, classic_clicks_given_up=1)
    data["goals"] = [dict(goal="private", met=True, wall_ms=start, started_ms=i*100, ended_ms=(i+1)*100)
                     for i in range(9)]
    target.write_text(json.dumps(data), encoding="utf-8")
    rows = [edge(t, policy == "original" or t < start, policy, start) for t in (8, 512, 6144)]
    (root / "check.log").write_text("\n".join(rows + trace() + ["facts: " + sub]), encoding="utf-8")
    return target


class PaceTest(unittest.TestCase):
    def test_exact_limit_uses_last_sent_even_before_change(self):
        for delay in (3000, 6000):
            events = [(8, True), (512, False), (delay, False), (delay + 8, True)]
            lines = [edge(t, sent, str(delay)) for t, sent in events] + [FINISH]
            self.assertEqual(requests(lines, str(delay), 512), events)
            self.assertEqual(interval(events, 512, delay + 8), dict(attempts=2, sent=0))

    def test_first_request_and_skip(self):
        for policy in ("3000", "6000", "skip"):
            lines = [edge(512, policy != "skip", policy), FINISH]
            self.assertEqual(requests(lines, policy, 512), [(512, policy != "skip")])

    def test_invalid_edges_or_context(self):
        for rows in ([edge(512, False)], [edge(8)], [edge(8), edge(512)], [edge(512), edge(512, False)],
                     [edge(513)], [edge(512, True, "other")], [edge(512, True, "3000", 8)],
                     ["spire-medpac broken"], [FINISH, edge(512)]):
            with self.subTest(rows=rows), self.assertRaises(ValueError):
                requests([*rows, FINISH], "3000", 512)
        self.assertRaises(ValueError, requests, [edge(512)], "3000", 512)

    def test_zero_duration_goal_and_corrupt_diagnostics(self):
        home = Path(self.enterContext(tempfile.TemporaryDirectory()))
        a, b = home/"a", home/"b"
        for root, policy, start in [(a, "original", 0), (b, "skip", 512)]:
            target = run(root, policy, start)
            data = json.loads(target.read_bytes())
            data["goals"][5].update(ended_ms=512)
            data["goals"][6].update(started_ms=512, ended_ms=680 if root == b else 700)
            target.write_text(json.dumps(data), encoding="utf-8")
        report = comparison(a, b, "skip", 512)
        self.assertEqual((report["goal_number"], report["goal_ms"]), (7, [188, 168]))
        data["faults"] = ["unexpected"]
        target.write_text(json.dumps(data), encoding="utf-8")
        self.assertRaisesRegex(ValueError, "disagrees", comparison, a, b, "skip", 512)

    def test_compare_reports_without_exposing_log_or_save(self):
        home = Path(self.enterContext(tempfile.TemporaryDirectory()))
        a, b = home/"a", home/"b"
        run(a, "original", 0)
        target = run(b, "skip", 512)
        result = comparison(a, b, "skip", 512)
        self.assertTrue(result["same_simulation"])
        self.assertFalse(result["same_requests"])
        self.assertEqual(result["requests"], [dict(attempts=2, sent=n) for n in (2, 0)])
        self.assertEqual(result["timeout_requests"], [[dict(attempts=1, sent=n, elapsed_ms=6000)] for n in (1, 0)])
        self.assertEqual((result["goal_number"], result["goal_ms"]), (6, [100, 100]))
        for k in ("private", "synthetic-checkpoint", home.name):
            self.assertNotIn(k, str(result))
        data = json.loads(target.read_bytes())
        data["goals"][5]["goal"] = "different"
        target.write_text(json.dumps(data), encoding="utf-8")
        self.assertRaisesRegex(ValueError, "active goals", comparison, a, b, "skip", 512)
        data["goals"][5]["goal"] = "private"
        data["goals"][0]["goal"] = "different"
        target.write_text(json.dumps(data), encoding="utf-8")
        self.assertRaisesRegex(ValueError, "before", comparison, a, b, "skip", 512)
        (b / "start.kjkv").write_bytes(b"different")
        self.assertRaisesRegex(ValueError, "checkpoint", comparison, a, b, "skip", 512)


if __name__ == "__main__":
    unittest.main()
