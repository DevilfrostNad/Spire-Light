"""Synthetic voice and camera data for the free-camera round trip."""
import unittest

import dialogue_photo as photo


SHOT = photo.SHOTS["trask"]


def fixture(profile):
    rows = {}
    plan = {"entered": None, **photo.sequence(profile)}
    for k in ("speech", *plan, "back", "s7"):
        active = k in plan
        rows[k] = dict(
            sim=dict(tick=SHOT.ticks[0] + (k == "s7"), module=SHOT.module, hash="a"*64),
            rtwp=dict(mode=None, me=dict(locomotion="JaDefault", rig="JaHybrid")),
            pipelines=dict(total=1, failed=0, waiting=0),
            camera_frame=dict(yaw=0),
            characters=dict(roster=[dict(id=10, who=SHOT.character)]),
            dialogue=dict(dialog=SHOT.dialog, entry=SHOT.entry, lip_keys=SHOT.keys, voiced=True,
                          mouth=dict(bound=True, posed=True, coarticulation=True, speaker=10),
                          speech_sample=dict(at=0.25, duration=3.0, envelope=0.4)),
            photo=dict(on=active, native_size=True, speed="Stopped" if active else None,
                       focus_m=plan.get(k), shot=[[1, 2, 3], [4, 5, 6], 55] if active else None))
    return rows


class DialoguePhotoTest(unittest.TestCase):
    def test_round_trip(self):
        for profile, count, key, presses, last in (
                ("near", 9, "BracketLeft", 8, 0.5), ("far", 13, "BracketRight", 12, 16),
                ("exit", 2, "BracketLeft", 4, 1)):
            with self.subTest(profile=profile):
                rows = fixture(profile)
                command = photo.commands(SHOT, profile)
                self.assertEqual(command.count(key), presses)
                self.assertEqual(command.count("ui keys tap F2"), 2)
                self.assertTrue(command.endswith("dump s7; quit"))
                values = [r["photo"]["focus_m"] for r in rows.values() if r["photo"]["focus_m"]]
                self.assertEqual((values[0], values[-1]), (2, last))
                result = photo.verify(rows, SHOT, "ja", profile, True)
                self.assertEqual(result["distances"], count)
                with self.assertRaises(ValueError):
                    photo.verify(rows, SHOT, "ja", profile, False)

    def test_regressions(self):
        for name, group, key, value in (
                ("entered", "photo", "shot", []), ("d1", "photo", "focus_m", 2.0),
                ("d8", "photo", "shot", [[1, 2, 3], [4, 5, 6], 65]),
                ("d4", "photo", "native_size", False), ("d3", "sim", "hash", "b"*64),
                ("d6", "dialogue", "entry", 56), ("d7", "pipelines", "waiting", 1),
                ("clear", "photo", "focus_m", 1), ("back", "photo", "on", True),
                ("back", "photo", "shot", [1]), ("back", "camera_frame", "yaw", 1),
                ("s7", "sim", "tick", SHOT.ticks[0]), ("s7", "pipelines", "failed", 1)):
            with self.subTest(name=name, key=key), self.assertRaises(ValueError):
                rows = fixture("near")
                rows[name][group][key] = value
                photo.verify(rows, SHOT, "ja", "near", True)

    def test_voice_progress_while_frozen(self):
        rows = fixture("exit")
        rows["closer"]["dialogue"]["speech_sample"]["at"] += 0.2
        with self.assertRaisesRegex(ValueError, "speech changed"):
            photo.verify(rows, SHOT, "ja", "exit", True)
