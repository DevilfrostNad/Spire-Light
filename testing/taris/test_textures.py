"""Exercise the capture checks without game files, logs or Pillow."""
from pathlib import Path
import unittest
from unittest.mock import patch

import check_textures as t


def sample(label):
    roster = [{} for _ in range(15)]
    for i, tag in ((3, "tar02_medicaldrd"), (7, "sithpatrol022"), (14, "tar02_shopdroid")):
        roster[i]["who"] = tag
    return dict(sim=dict(module="tar_m02ac", tick=t.TICKS[label], hash="a"*64, script_faults=[], cap_hits=0),
                pipelines=dict(total=10, waiting=0, failed=0), ui=dict(window=[960, 540], refusals=[]),
                duel=dict(rules="ja"), rtwp=dict(mode=None), characters=dict(roster=roster),
                script_fx=dict(live=[], held=[]))


class TextureChecks(unittest.TestCase):
    def test_order(self):
        layers = [dict(kind="install"), dict(kind="override", enabled=False)]
        for name in t.BASE + (t.BEAM, t.DROID):
            path = ("../../App/Mods/" if name in t.BASE else "../Addons/") + name
            layers.append(dict(kind="mod_folder", name=name, path=path))
        profile = dict(game="k1", layers=layers)
        t.profile_order(profile, "bd")
        self.assertRaises(ValueError, t.profile_order, profile, "db")
        layers[-1]["enabled"] = False
        t.profile_order(profile, "beam")
        layers[-2]["path"] = "../Addons/other"
        self.assertRaises(ValueError, t.profile_order, profile, "beam")
        layers[-2]["enabled"] = False
        t.profile_order(profile, "off")
        layers[1]["enabled"] = True
        self.assertRaises(ValueError, t.profile_order, profile, "off")

    def test_medical(self):
        facts = sample("med")
        self.assertEqual(t.state(facts, "med", "ja"), "a"*64)
        self.assertRaises(ValueError, t.state, facts, "med", "classic")
        facts["duel"]["rules"] = "advanced"
        facts["rtwp"]["mode"] = "kjk.kotor.classic_rtwp"
        t.state(facts, "med", "classic")
        for field, key, value in (("sim", "tick", 126), ("sim", "hash", ""), ("sim", "cap_hits", 1),
                                  ("pipelines", "waiting", 1), ("ui", "window", [1280, 720])):
            old = facts[field][key]
            facts[field][key] = value
            self.assertRaises(ValueError, t.state, facts, "med", "classic")
            facts[field][key] = old
        facts["characters"]["roster"][3]["who"] = "tar02_droidprot"
        self.assertRaises(ValueError, t.state, facts, "med", "classic")

    def test_drain(self):
        facts = sample("hit")
        fx = facts["script_fx"]
        fx["held"].append("vfx/v_bem_drainlife")
        self.assertRaises(ValueError, t.state, facts, "hit", "ja")
        spray = ["emitter", ["fx_drain", "Lighten Linked"], None, None, 3]
        fx["live"].append(dict(model="v_drain_dur", sprays=[spray]))
        t.state(facts, "hit", "ja")
        spray[-1] = 0
        self.assertRaises(ValueError, t.state, facts, "hit", "ja")
        facts["sim"]["tick"] = 480
        self.assertRaises(ValueError, t.state, facts, "finish", "ja")
        fx["held"].clear()
        t.state(facts, "finish", "ja")

    def test_classic_beam(self):
        for label in t.CLASSIC_SHOTS:
            facts = sample(label)
            self.assertRaises(ValueError, t.state, facts, label, "ja")
            facts["duel"]["rules"] = "advanced"
            facts["rtwp"]["mode"] = "kjk.kotor.classic_rtwp"
            active = label in ("s1", "s2", "s3")
            if active:
                self.assertRaises(ValueError, t.state, facts, label, "classic")
            else:
                t.state(facts, label, "classic")
            spray = ["emitter", ["fx_drain"], None, None, 3]
            fx = facts["script_fx"]
            fx["held"].append("vfx/v_bem_drainlife")
            fx["live"].append(dict(model="v_drain_dur", sprays=[spray]))
            if active:
                t.state(facts, label, "classic")
                spray[-1] = 0
            self.assertRaises(ValueError, t.state, facts, label, "classic")

    def test_red(self):
        class Image:
            def crop(self, box):
                self.box = box
                return self

            def getdata(self):
                return [(160, 0, 0), (161, 120, 120), (255, 215, 0), (255, 0, 215), (255, 0, 0)]

        im = Image()
        self.assertEqual(t.red_count(im), 2)
        self.assertEqual(im.box, (300, 180, 630, 260))
        self.assertEqual(t.red_count(im, "classic"), 2)
        self.assertEqual(im.box, (300, 253, 630, 310))

    def test_incomplete_or_different(self):
        dirs = [Path(str(i)) for i in range(5)]
        self.assertRaises(ValueError, t.compare, Path(), dirs[:4], "ja", True)
        self.assertRaises(ValueError, t.compare, Path(), [dirs[0]]*5, "ja", True)
        with patch.object(t, "read_run", side_effect=[("gpu", "rev", ["a"]), ("gpu", "rev", ["b"])]):
            self.assertRaisesRegex(ValueError, "simulation state", t.compare, Path(), dirs, "ja", True)
