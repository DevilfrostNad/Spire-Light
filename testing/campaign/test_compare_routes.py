from pathlib import Path
import tempfile
import unittest

from compare_routes import comparison, locate
from run_chain import HYBRID_COUNTS


def route():
    return dict(verb="playthrough", game="k1", goals=[dict(goal="enter", met=True)],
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
