from pathlib import Path
import tempfile
import unittest

from compare_routes import comparison, locate
from run_chain import HYBRID_COUNTS


def route():
    return dict(verb="playthrough", game="k1", goals=[dict(goal="enter", met=True, started_ms=0, ended_ms=100)],
                ms=1700, blocked=0, flags={}, globals={}, party={}, fights=[],
                faults=[], runaways=[], aborted=[], gaps={}, missing={},
                hybrid=dict.fromkeys(HYBRID_COUNTS, 0))


class CompareRoutes(unittest.TestCase):
    def test_same_total_different_outcome(self):
        a, b = route(), route()
        a["runaways"] = ["local event"]
        b["ms"] += 300
        b["goals"][0]["goal"] = "exit"
        b["flags"]["private flag"] = False
        b["globals"]["private var"] = 0
        b["party"] = dict(credits=10)
        b["hybrid"]["classic_steps"] += 1
        report = comparison({"tar": a}, {"tar": b})
        self.assertEqual(report["different_goals"], 1)
        self.assertEqual(report["different_variables"], 1)
        self.assertEqual(report["different_party"], 1)
        row = report["details"]["tar"]
        self.assertEqual(row["changed"]["flags"], 1)
        self.assertEqual(row["changed"]["globals"], 1)
        self.assertEqual(row["simulation_delta_ms"], 300)
        self.assertEqual(row["diagnostics"], {"runaways": [1, 0]})
        self.assertEqual(row["combat"], {"classic_steps": [0, 1]})
        self.assertNotIn("private", str(report))
        self.assertNotIn("local event", str(report))

    def test_repeated_goals_and_party_fields(self):
        a, b = route(), route()
        a["goals"] += [dict(goal="local encounter", met=True, started_ms=100, ended_ms=100)] * 2
        b["goals"] += [dict(goal="local encounter", met=True, started_ms=100, ended_ms=100)]
        b["party"]["health"] = ["private value"]
        b["party"]["gold"] = 0
        b["party"]["private key"] = 4
        report = comparison({"tar": a}, {"tar": b})
        self.assertEqual((report["goals_added"], report["goals_removed"]), (0, 1))
        self.assertEqual(report["party_changes"], dict(carried=0, gold=1, health=1, player=0, worn=0))
        self.assertFalse(report["details"]["tar"]["goals_reordered"])
        self.assertNotIn("private", str(report))
        self.assertNotIn("encounter", str(report))
        b["goals"] = [dict(g, started_ms=0, ended_ms=0) for g in reversed(a["goals"])]
        row = comparison({"tar": a}, {"tar": b})["details"]["tar"]
        self.assertTrue(row["goals_reordered"])
        self.assertFalse(row["same_goals"])
        self.assertEqual((row["goals_added"], row["goals_removed"]), (0, 0))

    def test_inherited_simulation_time_is_not_a_duration_change(self):
        a, b = route(), route()
        a["goals"] = [dict(goal="private step", met=True, module="secret",
                           started_ms=i * 100, ended_ms=(i + 1) * 100) for i in range(3)]
        b["goals"] = [dict(g, started_ms=g["started_ms"] + 80, ended_ms=g["ended_ms"] + 80,
                           wall_ms=9900) for g in a["goals"]]

        def result():
            report = comparison({"tar": a}, {"tar": b})
            self.assertNotIn("private", str(report))
            self.assertNotIn("secret", str(report))
            return report["details"]["tar"]["timing"]

        self.assertEqual(result(), dict(start_delta_ms=80, matched_prefix=3, changed_durations=0,
                                        first_duration_change=None))
        b["goals"][1]["ended_ms"] -= 50
        b["goals"][2]["started_ms"] -= 50
        self.assertEqual(result()["changed_durations"], 2)
        self.assertEqual(result()["first_duration_change"], dict(number=2, before_ms=100, after_ms=50))
        for key in ("goal", "module"):
            old = b["goals"][1][key]
            b["goals"][1][key] = "different"
            self.assertEqual(result()["matched_prefix"], 1)
            self.assertIsNone(result()["first_duration_change"])
            b["goals"][1][key] = old

    def test_bad_clocks_after_unmatched_goals_are_still_rejected(self):
        a, b = route(), route()
        for start, end in [(0, 30), (200, 190), (True, 300), (200, None), (120, 230.5)]:
            b["goals"] = [dict(goal="other", met=True, started_ms=0, ended_ms=100),
                          dict(goal="late", met=True, started_ms=start, ended_ms=end)]
            with self.assertRaisesRegex(ValueError, "clock"):
                comparison({"tar": a}, {"tar": b})

    def test_missing_or_blocked(self):
        with self.assertRaises(ValueError):
            comparison({"a": route()}, {"b": route()})
        bad = route()
        bad["goals"][0]["met"] = False
        with self.assertRaises(ValueError):
            comparison({"a": route()}, {"a": bad})

    def test_report_id_only(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp).resolve()
            log = root / "synthetic.log"
            run = "20260304-103010-77"
            folder = root / run
            folder.mkdir()
            (folder / "facts.json").write_bytes(b"{}")
            valid = f"facts: kjk-artifacts\\runs\\{run}\\facts.json\r\n"
            log.write_bytes(valid.encode())
            self.assertEqual(locate(log, root), folder / "facts.json")
            for bad in (valid * 2, valid.replace(run, ".."), valid.replace("kjk-artifacts", "other")):
                log.write_bytes(bad.encode())
                with self.assertRaises(ValueError):
                    locate(log, root)
