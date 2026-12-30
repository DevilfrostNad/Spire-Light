"""Synthetic dialogue state for offline CI. No game files needed."""
import unittest
from unittest.mock import patch

import speech_check as s


class SpeechCheck(unittest.TestCase):
    def setUp(self):
        shot = self.shot = s.SHOTS["trask"]
        self.facts = {
            "sim": dict(tick=shot.ticks[0], module=shot.module, hash="1" * 64),
            "rtwp": dict(mode=None, me=dict(locomotion="JaDefault", rig="JaHybrid")),
            "pipelines": dict(total=32, failed=0, waiting=0),
            "characters": {"roster": [dict(id=10, who=shot.character)]},
            "dialogue": dict(dialog=shot.dialog, entry=shot.entry, lip_keys=shot.keys, voiced=True,
                             mouth=dict(bound=True, posed=True, coarticulation=True, speaker=10),
                             speech_sample=dict(at=0.25, duration=3.0, envelope=0.4)),
        }

    def verify(self, on=True):
        return s.sample(self.facts, self.shot, "ja", self.shot.ticks[0], on)

    def test_speech(self):
        self.assertEqual(self.verify()["envelope"], 0.4)
        q = self.facts["dialogue"]
        for block, key, wrong in ((q, "voiced", False), (q, "lip_keys", 0), (q, "entry", 1),
                                  (q["mouth"], "speaker", 2), (q["mouth"], "posed", False),
                                  (q["mouth"], "coarticulation", False), (q["speech_sample"], "at", 4),
                                  (self.facts["pipelines"], "waiting", 1),
                                  (self.facts["rtwp"]["me"], "rig", "OdysseyNative"),
                                  (self.facts["sim"], "tick", self.shot.ticks[1])):
            with self.subTest(key=key), patch.dict(block, {key: wrong}):
                self.assertRaises(ValueError, self.verify)
        for value in (float("nan"), -0.5, 1.5, True, None):
            with patch.dict(q["speech_sample"], envelope=value):
                self.assertRaises(ValueError, self.verify)
        q["mouth"]["coarticulation"] = False
        self.assertRaises(ValueError, self.verify, False)
        del q["speech_sample"]
        self.assertIsNone(self.verify(False))

    def test_commands(self):
        for shot in s.SHOTS.values():
            seq = s.commands(shot)
            self.assertEqual(seq.count("screenshot face"), 4)
            self.assertIn("screenshot repeat; dump s4; tick run;", seq)
            self.assertNotIn("anim ", seq)
            self.assertEqual(list(shot.ticks), sorted(set(shot.ticks)))
            self.assertTrue(seq.endswith("dump s7; quit"))

    def test_world_state_agreement(self):
        with patch.object(s, "read", side_effect=[(["one"], []), (["two"], [])]):
            self.assertRaisesRegex(ValueError, "Unmatched", s.check, self.shot, "ja", "off", "on")
