"""Synthetic straight Taris patrol on the rendered floor."""
from copy import deepcopy
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import patrol_stride as stride
from test_droid_feet import facts


def frame(tick, lift=0, vertices=1257):
    f = facts()
    f.update(sim=dict(module="tar_m02ac", tick=tick, hz=125, hash="a"*64, cap_hits=0, script_faults=[]),
             rtwp=dict(mode="kjk.kotor.classic_rtwp"), ui=dict(window=[640, 360]),
             pipelines=dict(waiting=0, failed=0, total=11))
    x = (tick - 5160) / 100
    f["characters"]["roster"][0].update(legs_yaw=359, soles_m=[x, 0, 0])
    f["play"]["render_ms"] = 8 * tick
    d = f["droid_feet"][0]
    d.update(vertices=vertices, lift_m=lift/1000)
    for k in ("left", "right", "left_extra", "right_extra"):
        d[k]["drawn_m"] = -0.003
        for field in ("low_m", "pivot_m", "centre_m"):
            d[k][field][0] = x
            d[k][field][2] += lift / 1000
    f["droid_feet"].extend(dict(id=i, model="c_drdprot", lift_m=0.0) for i in (3, 14))
    return f


class Patrol(unittest.TestCase):
    def test_exact_ticks(self):
        cmds = stride.commands()
        self.assertEqual(cmds.count("dump p"), 141)
        self.assertTrue(cmds.endswith("tick 6000; dump p6000; quit"))
        self.assertIn("tick 5160; dump p5160;", cmds)

    def test_foot_and_floor(self):
        rows = [stride.measure(frame(t), t, 0, 1257) for t in stride.TICKS]
        summary = stride.summarise(rows)
        self.assertEqual(summary["support"]["penetration"], 141)
        self.assertEqual(summary["lowest_piece_below_10mm"], {"right_extra": 141})
        self.assertEqual(summary["floor_delta_mm"], [-3.0, -3.0])
        self.assertEqual(summary["path_m"], 8.4)
        for mutation in (lambda r: r.pop(), lambda r: r[3].update(root=[0, 0, 0]),
                         lambda r: r[2].update(time=r[1]["time"]),
                         lambda r: r[1].update(root=[0.06, 0, 0.1])):
            broken = deepcopy(rows)
            mutation(broken)
            with self.assertRaises(ValueError):
                stride.summarise(broken)

    def test_reject_wrong_scene_or_probe(self):
        for mutation in (lambda f: f["sim"].update(tick=5161), lambda f: f["sim"].update(cap_hits=1),
                         lambda f: f["sim"].update(script_faults=["fault"]),
                         lambda f: f["pipelines"].update(waiting=1),
                         lambda f: f["rtwp"].update(mode="other"),
                         lambda f: f["characters"]["roster"][0].update(legs_yaw=200),
                         lambda f: f["droid_feet"][1].update(lift_m=0.012),
                         lambda f: f["droid_feet"][0].update(vertices=1257)):
            f = frame(5160, 12, 1354)
            mutation(f)
            with self.assertRaises(ValueError):
                stride.measure(f, 5160, 12, 1354)

    def test_require_matching_simulation(self):
        import json
        with tempfile.TemporaryDirectory() as root:
            paths = {k: Path(root) / k for k in stride.CASES}
            def read(path):
                tick = int(path.stem[1:])
                f = frame(tick, *stride.CASES[path.parent.name])
                if mismatch and tick == 5166 and path.parent.name == "detail":
                    f["sim"]["hash"] = "b"*64
                return json.dumps({"facts": f}).encode()
            with patch.object(Path, "read_bytes", read):
                mismatch = False
                result = stride.compare(paths)
                self.assertEqual(result["common_ticks"], 141)
                self.assertEqual(result["runs"]["base12"]["support"]["penetration"], 0)
                mismatch = True
                with self.assertRaisesRegex(ValueError, "changed at tick 5166"):
                    stride.compare(paths)
                with self.assertRaisesRegex(ValueError, "separate runs"):
                    stride.compare(dict(paths, detail=paths["base"]))


if __name__ == "__main__":
    unittest.main()
