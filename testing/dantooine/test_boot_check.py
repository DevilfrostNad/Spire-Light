"""Synthetic skinned foot and floor observations."""
import unittest

import boot_check as b
from test_contact_check import measured as contact_samples


def measured(mode="classic"):
    for row in contact_samples(mode):
        row["facts"]["sim"].update(source="live", step_async=False, script_faults=[], cap_hits=0, dropped_ms=0)
        yield row


def scan(mode="classic"):
    for i, row in enumerate(measured(mode)):
        def foot(low):
            cleared = dict(traced=4, min_gap_m=low, below_10mm=int(low < -0.01))
            return dict(vertices=4, drawn=cleared, collision=dict(cleared))
        data = dict(id=0, model="pmbbl", left=foot(-0.02 if i in (2, 4) else 0.01), right=foot(-0.002))
        row["facts"]["spire_boot_contact"] = data
        # The nominal sole misses one intersection, and reports a different one.
        if i in (2, 3):
            proxy = b.feet(row)["contact"]["after"][1 if i == 3 else 0]
            proxy["floor"] = [0.0, 0.0, 0.015]
        yield row


class Boot(unittest.TestCase):
    def test_compare_on_the_same_frame(self):
        for mode in ("classic", "ja"):
            report = b.evaluate(measured(mode), scan(mode), mode, "m", "on")
            self.assertEqual(report["shared_ticks"], 210)
            surface = report["surfaces"]["drawn"]
            self.assertEqual((surface["both"], surface["proxy_only"], surface["neither"]), (1, 1, 417))
            self.assertEqual(surface["vertices_only"], 1)
            self.assertEqual(surface["worst"], dict(tick=381, side="left", vertices_mm=-20, proxy_mm=-15))
            self.assertEqual(surface, report["surfaces"]["collision"])
            clips = report["by_clip"]["drawn"]
            self.assertEqual("BOTH_WALKBACK1" in clips, mode == "ja")
            for key in ("positions", "incomplete", "both", "proxy_only", "vertices_only", "neither"):
                self.assertEqual(sum(v[key] for v in clips.values()), surface[key])
            self.assertEqual(clips["BOTH_WALK1"]["vertices_only"], 1)

    def test_missing_floor_reduces_coverage(self):
        rows = list(scan())
        rows[2]["facts"]["spire_boot_contact"]["left"]["drawn"]["traced"] = 3
        surfaces = b.evaluate(measured(), rows, "classic", "m", "on")["surfaces"]
        self.assertEqual(surfaces["drawn"]["incomplete"], 1)
        self.assertEqual(surfaces["drawn"]["both"], 0)
        self.assertEqual(surfaces["collision"]["both"], 1)
        self.assertEqual(b.summarize([(1, "left", -0.02, None)]), dict(positions=1, incomplete=1))

    def test_wrong_counters_or_gap(self):
        for n, low, count in ((5, 0, 0), (0, 0, 0), (4, None, 1), (4, -0.1, 0), (4, 0.1, 1),
                              (3, float("nan"), 0), (True, 0.0, 0), (1, -0.02, 2)):
            with self.subTest(n=n, low=low):
                invalid = dict(traced=n, min_gap_m=low, below_10mm=count)
                self.assertRaises(ValueError, b.gap, invalid, 4)

    def test_require_the_same_synchronous_clock(self):
        for key, value in (("step_async", True), ("cap_hits", 1), ("dropped_ms", 8),
                           ("script_faults", ["unexpected"]), ("source", "replay")):
            rows = list(measured())
            rows[3]["facts"]["sim"][key] = value
            self.assertRaisesRegex(ValueError, "synchronous", b.evaluate, rows, scan(), "classic", "m", "on")
        rows = list(scan())
        sim = rows[-1]["facts"]["sim"]
        sim["tick"] += 1
        sim["hash"] = "c" * 64
        self.assertRaisesRegex(ValueError, "exactly the same ticks", b.evaluate,
                               measured(), rows, "classic", "m", "on")

    def test_compare_plants_uses_the_same_visible_floor_and_ticks(self):
        def pair(drawn, delta):
            result = [list(measured()), list(scan())]
            for sample in result:
                for row in sample:
                    b.feet(row)["contact"]["drawn"] = drawn
                    if delta:
                        row["facts"]["sim"]["hash"] = "b" * 64
            return result
        data = {"on": pair(True, False), "collision": pair(False, False)}
        drawn = data["collision"][1][4]["facts"]["spire_boot_contact"]["left"]["drawn"]
        drawn["traced"] = 3
        report = b.compare_plants(data, "classic", "m")
        p = report["paired_drawn"]
        self.assertEqual((p["common"], p["excluded"]), (419, 1))
        self.assertEqual(p["on"], dict(below=1, above=0, min_mm=-20))
        self.assertEqual(p["collision"], p["on"])
        self.assertEqual(report["collision"]["proxy_floor"], "collision")
        data["collision"] = pair(False, True)
        self.assertRaisesRegex(ValueError, "across plant", b.compare_plants, data, "classic", "m")

    def test_missing_and_duplicate_foot(self):
        row = (22, "left", 0, None)
        for before, after in (([row], [row]), ([row, row], [row]), ([row], [])):
            self.assertRaises(ValueError, b.compare_floors, before, after)

    def test_reject_unmatched_pair(self):
        for edit in ("id", "model", "vertices", "hash"):
            rows = list(scan())
            data = rows[3]["facts"]["spire_boot_contact"]
            if edit == "id":
                data["id"] = 1
            if edit == "model":
                data["model"] = "pfbbl"
            if edit == "vertices":
                data["left"]["vertices"] = 5
            if edit == "hash":
                rows[3]["facts"]["sim"]["hash"] = "b" * 64
            self.assertRaises(ValueError, b.evaluate, measured(), rows, "classic", "m", "on")
        self.assertRaises(ValueError, b.evaluate, scan(), scan(), "classic", "m", "on")


if __name__ == "__main__":
    unittest.main()
