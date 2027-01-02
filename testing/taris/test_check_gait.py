"""Synthetic paired K1 gait dumps, independent of KJK and game data."""
import json
from pathlib import Path
import tempfile
import unittest

import check_gait as gait


def write(path, data):
    path.write_text(json.dumps(data), encoding="utf-8")


def fixture(run, mode, overlap=True):
    states = [("BOTH_STAND1", {"pause1": 1}),
              ("BOTH_WALK1", {"pause1": 0.5, "walk": 0.5}),
              ("BOTH_RUN1", {"pause1": 0.25, "walk": 0.25, "run": 0.25}
               if overlap else {"walk": 0.75, "run": 0.25}),
              ("BOTH_RUN1", {"run": 1})]
    if mode == "ja":
        states.extend([("BOTH_WALKBACK1", {}), ("BOTH_STAND1", {"pause1": 1})])
    script = "; ".join(f"dump m{i:03}" for i in range(len(states)))
    write(run / "manifest.json", dict(headless=True, git="test", run=run.name,
                                      script=script, render_adapter="synthetic"))
    key, loco, rig = gait.MODES[mode]
    for i, (legs, weights) in enumerate(states):
        tick = 375 + i * 2
        me = dict(entity=0, locomotion=loco, rig=rig, hp=12, pos=[i, 1, 0])
        player = dict(id=0, who="player 0", alive=True, hp=12.0, soles_m=[i, 1, 0],
                      legs=legs, torso=legs, clip=dict(gait=weights))
        drawn = [dict(clip=k, weight=v) for k, v in weights.items()]
        facts = dict(sim=dict(source="live", tick=tick, module="danm14aa", hash=f"{tick:064x}",
                              script_faults=[], cap_hits=0, dropped_ms=0),
                     rtwp=dict(me=me, tick=tick, mode=key, anim=dict(drawn=drawn)),
                     scene=dict(name="play pmbbl in danm14aa"), characters=dict(roster=[player]),
                     pipelines=dict(total=1, waiting=0, failed=0),
                     camera_frame=dict(camera_at=[1, 2, 3], view=[1, 2, 3], fov=80))
        write(run / f"m{i:03}.json", dict(frame=i, facts=facts))


class CompareGait(unittest.TestCase):
    def setUp(self):
        root = Path(self.enterContext(tempfile.TemporaryDirectory()))
        self.off, self.on = root / "off", root / "on"
        for folder in (self.off, self.on):
            folder.mkdir()
            fixture(folder, "classic")

    def compare(self, mode="classic", **opts):
        return gait.check(self.off, self.on, mode, **opts)

    def test_matched_and_ja_exit(self):
        for mode in gait.MODES:
            for run in (self.off, self.on):
                fixture(run, mode)
            result = self.compare(mode)
            self.assertEqual(result["overlap_ticks"], [379])
            self.assertEqual(result["result"], "matched_overlap")
            self.assertEqual(result["samples"][2]["off"]["pause1"], 0.25)
            self.assertEqual(result["samples"][2]["off"], result["samples"][2]["on"])
            self.assertIs(result["correction_verified"], False)
            if mode == "ja":
                self.assertEqual(result["samples"][4]["on"], {})

    def test_no_overlap_only_by_explicit_request(self):
        for run in (self.off, self.on):
            fixture(run, "classic", overlap=False)
        with self.assertRaisesRegex(ValueError, "overlap"):
            self.compare()
        result = self.compare(allow_no_overlap=True)
        self.assertEqual(result["result"], "no_overlap")
        self.assertFalse(result["correction_verified"])
        self.assertEqual(result["overlap_ticks"], [])

    def test_independent_runs_and_complete_sequence(self):
        with self.assertRaisesRegex(ValueError, "independent"):
            gait.check(self.off, self.off, "classic")
        for run in (self.off, self.on):
            (run / "m003.json").unlink()
        with self.assertRaisesRegex(ValueError, "Missing"):
            self.compare()
        for run in (self.off, self.on):
            fixture(run, "classic")
        for script in ("", "dump m001; dump m002; dump m003", "dump m000; dump m002; dump m003",
                       "dump m000; dump m001; dump m001"):
            path = self.on / "manifest.json"
            write(path, dict(json.loads(path.read_bytes()), script=script))
            with self.assertRaisesRegex(ValueError, "consecutive"):
                self.compare(allow_no_overlap=True)

    def test_optional_hp_and_explicit_weight_tolerance(self):
        for run in (self.off, self.on):
            path = run / "m001.json"
            shot = json.loads(path.read_bytes())
            f = shot["facts"]
            del f["rtwp"]["me"]["hp"], f["characters"]["roster"][0]["hp"]
            if run == self.on:
                weights = {"pause1": 0.501, "walk": 0.499}
                f["characters"]["roster"][0]["clip"]["gait"] = weights
                f["rtwp"]["anim"]["drawn"] = [dict(clip=k, weight=v) for k, v in weights.items()]
            write(path, shot)
        with self.assertRaisesRegex(ValueError, "Weight difference"):
            self.compare()
        result = self.compare(weight_tolerance=0.002)
        self.assertAlmostEqual(result["max_weight_delta"], 0.001)
        self.assertFalse(result["samples"][1]["hp_checked"])

    def test_bad_samples_are_never_no_overlap(self):
        path = self.on / "m002.json"
        original = path.read_bytes()
        for field, value in [("sim.hash", "a" * 64), ("sim.tick", 380), ("sim.dropped_ms", 1),
                             ("rtwp.mode", None), ("rtwp.me.hp", 1), ("rtwp.me.pos", [1, 1, 1]),
                             ("camera_frame.fov", 75), ("pipelines.waiting", 1),
                             ("characters.roster", []), ("rtwp.anim.drawn", [])]:
            with self.subTest(field=field):
                shot = json.loads(original)
                frag = shot["facts"]
                *prefix, last = field.split(".")
                for key in prefix:
                    frag = frag[key]
                frag[last] = value
                write(path, shot)
                with self.assertRaises(ValueError):
                    self.compare(allow_no_overlap=True)
        for bad in (None, {}, {"walk": float("nan")}, {"walk": 0}):
            shot = json.loads(original)
            shot["facts"]["characters"]["roster"][0]["clip"]["gait"] = bad
            write(path, shot)
            with self.assertRaises(ValueError):
                self.compare(allow_no_overlap=True)


if __name__ == "__main__":
    unittest.main()
