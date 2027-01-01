"""Synthetic tests for the PFHC01 capture checks. No game assets needed."""
import unittest

import eyelid_check as lids


class Eyelids(unittest.TestCase):
    def test_commands(self):
        for mode, camera in lids.CAMERA.items():
            text = lids.commands(mode)
            self.assertIn(f"camera {camera};", text)
            self.assertNotIn("anim ", text)
            self.assertEqual(text.count("dump "), len(lids.TICKS))
            self.assertEqual(list(lids.TICKS), sorted(set(lids.TICKS)))
            for t in lids.TICKS:
                self.assertIn(f"dump d{t}; screenshot b{t};", text)
            self.assertTrue(text.endswith("screenshot repeat; quit"))

    def test_dialogue_reset(self):
        cmd = lids.commands("ja", True)
        self.assertNotIn("anim ", cmd)
        self.assertEqual(cmd.count("alignment "), 2)
        self.assertEqual(cmd.count("screenshot "), len(lids.DIALOG_TICKS) + 1)
        neutral = 'pfbal pfhc01 None Some("pfbal01") None'
        dark = 'pfbal pfhc01 Some("pfhc01d1") Some("pfbal01") None'
        states = [{"sim": {"tick": tick, "module": "end_m01aa"},
                   "wardrobe": {"dressings": i, "loading": [], "wears": [model]}}
                  for i, (tick, model) in enumerate(((4110, neutral), (4125, dark), (4126, neutral)))]
        lids.check_reset(states)
        with self.assertRaises(ValueError):
            lids.check_reset(states[:2])
        states[2]["wardrobe"]["wears"] = [dark]
        with self.assertRaises(ValueError):
            lids.check_reset(states)

    def test_traces(self):
        left = "Spire Light eyelids pfhc01 clip=pause1 node=eyeLlid changed=2/8"
        right = left.replace("eyeLlid", "eyeRlid")
        lids.evidence("", False)
        lids.evidence(left + "\n" + right, True)
        with self.assertRaises(ValueError):
            lids.evidence(left, False)
        for wrong in ("", left, right.replace("2/8", "0/8"), right.replace("2/8", "9/8"),
                      right.replace("pfhc01", "n_traskh"), right.replace("pause1", "listen")):
            with self.subTest(wrong=wrong), self.assertRaises(ValueError):
                lids.evidence(left + "\n" + wrong, True)

    def test_pose_checks(self):
        clip = {"gait": {"pause1": 1.0}, "acted": []}
        actor = {"id": 0, "head_pitch": 0, "head_yaw": 0, "clip": clip}
        f = {"sim": {"tick": 310, "module": "tar_m02ac", "hash": "1" * 64,
                     "script_faults": [], "cap_hits": 0},
             "ui": {"refusals": []}, "pipelines": {"total": 1, "failed": 0, "waiting": 0},
             "rtwp": {"mode": None, "me": {"locomotion": "JaDefault", "rig": "JaHybrid"}},
             "wardrobe": {"loading": [], "wears": ['pfbal pfhc01 None Some("pfbal01") None']},
             "characters": {"roster": [actor]}, "camera_frame": {"view": [0, 0, 0]},
             "render_adapter": {"backend": "Vulkan"}, "lighting": {"active": 3}}
        self.assertEqual(lids.sample(f, "ja", 310)[0], "1" * 64)
        with self.assertRaises(ValueError):
            lids.sample(f, "classic", 310)
        for part, key, wrong in ((actor, "head_yaw", 0.1), (actor, "head_pitch", 0.1),
                                 (clip, "gait", {"pause1": 0.4}), (clip, "acted", ["other"]),
                                 (f["sim"], "tick", 312), (f["wardrobe"], "wears", ["other"]),
                                 (f["pipelines"], "waiting", 1), (f["ui"], "refusals", ["x"])):
            saved, part[key] = part[key], wrong
            with self.subTest(key=key), self.assertRaises(ValueError):
                lids.sample(f, "ja", 310)
            part[key] = saved
        f["sim"].update(module="end_m01aa", tick=4435)
        f["wardrobe"]["dressings"] = 2
        f["dialogue"] = {"dialog": "end_trask01", "entry": 55, "answering": True}
        lids.sample(f, "ja", 4435, True)
        f["dialogue"]["entry"] = 57
        with self.assertRaises(ValueError):
            lids.sample(f, "ja", 4435, True)
