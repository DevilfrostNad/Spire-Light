import io
import unittest

from turn_check import angle, changes, compare, motion, speed, visible


def sequence():
    rows = []
    for i in range(66):
        tick = 5040 + 2*i
        yaw = 183.68 + min(175.15, max(0, i-30)*20)
        actor = dict(id=9, who="tar02_droidprot", legs_yaw=yaw, legs="BOTH_STAND1" if i <= 30 else "BOTH_WALK1")
        facts = dict(sim=dict(module="tar_m02ac", tick=tick, hash=f"{tick:064x}"),
                     pipelines=dict(waiting=0, failed=0), characters=dict(roster=[actor]),
                     rtwp=dict(mode="kjk.kotor.classic_rtwp"), play=dict(render_ms=i*16))
        rows.append(dict(frame=101+i, facts=facts))
    return rows


class Turn(unittest.TestCase):
    def test_motion_at_same_tick(self):
        rows = sequence()
        rows[33]["facts"]["sim"] = rows[32]["facts"]["sim"].copy()
        ticks, angles, stats = motion(rows)
        self.assertEqual(len(ticks), 65)
        self.assertEqual(stats["same_tick_max_deg"], 20)
        self.assertEqual(stats["speed_deg_s"], [1250, 1250])
        self.assertEqual(angle(358, 1), 3)
        rows[33]["facts"]["sim"]["hash"] = "0"*64
        with self.assertRaises(ValueError):
            motion(rows)

    def test_clocks(self):
        self.assertEqual(speed([0, 10, 30], [190, 200, 220])["speed_deg_s"], [1000, 1000])
        for times in ([0, 0, 20], [0, 15, 14], [0, 1, float("nan")]):
            with self.assertRaises(ValueError):
                speed(times, [190, 200, 220])

    def test_mismatch_and_gaps(self):
        data = {n: motion(sequence()) for n in ("a", "b", "c", "d")}
        self.assertEqual(compare(data)["shared_ticks"], 66)
        data["b"][0][5106] = "b"*64
        with self.assertRaisesRegex(ValueError, "mismatch"):
            compare(data)
        rows = sequence()
        rows[50]["frame"] += 1
        with self.assertRaises(ValueError):
            motion(rows)

    def test_no_visible_motion(self):
        counts = [0]*67
        counts[20] = counts[39] = 50
        with self.assertRaisesRegex(ValueError, "No visible"):
            visible(counts)
        counts[38] = 51
        self.assertEqual(visible(counts), dict(idle_max=50, pivot_min=0, pivot_max=51))

    def test_short_recording(self):
        with self.assertRaisesRegex(ValueError, "Short RGB"):
            changes(io.BytesIO(b"short"))


if __name__ == "__main__":
    unittest.main()
