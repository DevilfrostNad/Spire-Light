import unittest

from round_check import summarize


FINISH = "playthrough: 9 goals, 9 met, 0 blocked; 54.0 s of play; faults 0, runaways 0, aborted 0, gaps 0, missing scripts 1"


def trace(offset=0):
    rows = []
    for t in range(512 + offset, 6144 + offset, 512):
        rows.append(f"spire-qa step ms={t} actor=0 target=9 next=123 cc=0 nav=true moving=true "
                    "active=false round=8 queued=3 front=Some((1, 9))")
        rows.append(f"spire-qa reach ms={t} actor=0 foe=9 dist_cm=240 reach_cm=225 los=true nav=true")
    return rows + [f"spire-qa stuck ms={6144 + offset} foe=SimId(9) distance=2.40 hp=1800 elapsed=6000", FINISH]


def movement(walker=False):
    for line in trace():
        if line.startswith("spire-qa step"):
            stamp = line.split()[2]
            yield (f"spire-qa steer {stamp} actor=0 foe=9 ground=true held=false forward=0 right=0 "
                   "range=1800 x=15 y=20 z=4 dx=-2400 dy=0 dz=-7")
            if walker:
                yield (f"spire-qa walker {stamp} actor=0 foe=9 ground_goal=-2400,0,-7 goal=-2400,0,-7 "
                       "has_waypoint=false waypoint=0,0,0 next=false link=false beside=true stuck=false "
                       "stage=0 stalls=1 bumps=0 since=123 direct=1")
            yield f"spire-qa body {stamp} actor=0 who=0 space=350 still=false dx=0 dy=0 dz=0"
            yield f"spire-qa body {stamp} actor=0 who=9 space=350 still=true dx=-2400 dy=0 dz=-7"
        yield line


class SteeringCheck(unittest.TestCase):
    def test_strict_joins(self):
        rows = list(movement())
        s = summarize(rows, steering=True)["longest_pursuit"]["steering"]
        self.assertEqual(s, dict(samples=11, zero_input=11, ground=11, held=0, distinct_positions_mm=1, distinct_goal_offsets_mm=1,
                                 ranges_mm=[1800], nearby_others_max=0, actor_spaces_mm=[350], target_spaces_mm=[350]))
        self.assertNotIn("steering", summarize(rows)["longest_pursuit"])
        for bad in (trace(), rows[1:], rows[:2] + rows[3:], [rows[0], *rows],
                    [rows[0].replace("512", "520"), *rows[1:]], [rows[0].replace("foe=9", "foe=2"), *rows[1:]],
                    [rows[0].replace("-2400", "-2410"), *rows[1:]]):
            with self.assertRaises(ValueError):
                summarize(bad, steering=True)

    def test_walker_observations(self):
        rows = list(movement(True))
        rows[0] = rows[0].replace("x=15", "x=13").replace("forward=0", "forward=127")
        rows[1] = rows[1].replace("direct=1", "direct=-1")
        s = summarize(rows, steering=True)["longest_pursuit"]["steering"]
        self.assertEqual((s["distinct_positions_mm"], s["zero_input"]), (2, 10))
        self.assertEqual(s["walker"], dict(with_waypoint=0, beside=11, stuck=0, direct=10, unchecked=1,
                                          goal_differs=0, stages=[0], waiting=0, deadlines=0, max_remaining_ms=0))
        with self.assertRaisesRegex(ValueError, "Incomplete walker"):
            summarize(rows[:1] + rows[2:], steering=True)


    def test_wait_for_new_route(self):
        rows = [s.replace("since=123", "since=2048").replace("beside=true", "beside=false") for s in movement(True)]
        rows[1] = rows[1].replace("has_waypoint=false", "has_waypoint=true")
        rows[-7] = rows[-7].replace("since=2048", "since=6500")
        w = summarize(rows, steering=True)["longest_pursuit"]["steering"]["walker"]
        self.assertEqual((w["waiting"], w["deadlines"], w["max_remaining_ms"]), (3, 2, 1024))


class RoundCheck(unittest.TestCase):
    def test_pursuit(self):
        data = summarize(trace())
        self.assertEqual((data["goals"], data["missing"]), (9, 1))
        self.assertEqual(data["timeouts"], [dict(samples=11, active=0, pursuing=11, stunned=0, stagger=0,
                                                item_front=0, attack_front=11, checks=11, visible=11,
                                                in_reach=0, clear_gap_cm=[15, 15], elapsed_ms=6000, distance_m=2.4)])

    def test_stun_bit_and_item_queue_are_independent(self):
        rows = [s.replace("cc=0", "cc=5").replace("(1, 9)", "(4, 0)") for s in trace()
                if " reach " not in s]
        rows[0] = rows[0].replace("cc=5", "cc=4").replace("queued=3 front=Some((4, 0))", "queued=0 front=None")
        t = summarize(rows)["timeouts"][0]
        self.assertEqual((t["stunned"], t["item_front"], t["checks"], t["clear_gap_cm"]), (10, 10, 0, None))

    def test_los_and_boundary(self):
        rows = trace()
        rows[1] = rows[1].replace("los=true", "los=false")
        rows[3] = rows[3].replace("240", "225")
        rows.insert(4, "spire-qa stagger ms=1024 actor=0 foe=9 until=2048")
        rows.insert(0, "spire-qa reach ms=136 actor=0 foe=6 dist_cm=150 reach_cm=225 los=true nav=false")
        t = summarize(rows)["timeouts"][0]
        self.assertEqual((t["visible"], t["in_reach"], t["clear_gap_cm"], t["stagger"]), (10, 1, [0, 15], 1))

    def test_each_interval_separately(self):
        rows = trace()[:-1] + trace(8192)
        self.assertEqual([t["samples"] for t in summarize(rows)["timeouts"]], [11, 11])

    def test_experimental_ai_is_explicit(self):
        rows = ["spire-qa k1-next applied", *trace()]
        with self.assertRaisesRegex(ValueError, "next-candidate"):
            summarize(rows)
        with self.assertRaisesRegex(ValueError, "next-candidate"):
            summarize(trace(), next_candidate=True)
        self.assertEqual(summarize(rows, next_candidate=True)["next_loads"], 1)
        self.assertEqual(summarize(trace()[:-2] + [FINISH])["timeouts"], [])
        with self.assertRaises(ValueError):
            summarize([FINISH])

    def test_pursuit_without_timeout(self):
        rows = trace()[:-2] + [FINISH]
        self.assertEqual(summarize(rows)["longest_pursuit"],
                         dict(samples=11, span_ms=5120, distance_cm=240, reach_cm=225))
        for a, b in (("actor=0", "actor=3"), ("foe=9", "foe=8"), ("los=true", "los=false"),
                     ("240", "241"), ("240", "225"), ("nav=true", "nav=false")):
            split = rows.copy()
            split[11] = split[11].replace(a, b)
            self.assertEqual(summarize(split)["longest_pursuit"]["samples"], 5)
        self.assertEqual(summarize(rows[:10] + rows[12:])["longest_pursuit"]["samples"], 5)
        self.assertIsNone(summarize(s.replace("moving=true", "moving=false") for s in rows)["longest_pursuit"])

    def test_incomplete_or_ambiguous_window(self):
        rows = trace()
        for bad in (rows[1:], rows[:-1], [rows[0], *rows], rows + rows, [FINISH],
                    [rows[0].replace("actor=0", "actor=1"), *rows[1:]],
                    [rows[0].replace("target=9", "target=99"), *rows[1:]],
                    [rows[0].replace("queued=3", "queued=0"), *rows[1:]],
                    [rows[0].replace("nav=true", "nav=maybe"), *rows[1:]],
                    [*rows[:-1], FINISH.replace("faults 0", "faults 1")],
                    [*rows[:-1], FINISH.replace("9 met", "8 met")]):
            with self.assertRaises(ValueError):
                summarize(bad)


if __name__ == "__main__":
    unittest.main()
