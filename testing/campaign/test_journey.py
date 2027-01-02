"""Synthetic tests for the rendered story checks. No saves or footage required."""
import struct
import unittest

import check_journey as j
from test_loads import dump


def fixtures(route, mode):
    _, origin, dest, mark = j.ROUTES[route]
    frames = {}
    for tick, tag in enumerate(("loaded", "arrival", "settled") if route == "leviathan"
                               else ("loaded", "ramp", "party", "settled"), 1):
        scene = dump(mode, tick)
        module = dest if tag in ("arrival", "settled") else origin
        scene["scene"]["name"] = "play test in " + module
        scene["sim"]["module"] = module
        scene["movies"] = {"play": True}
        scene["lifecycle"]["first"] = dict(module=origin, hash="a"*64)
        if module == dest:
            scene["lifecycle"]["installs"] = [dict(module=module, arrival=mark)]
        scene["ui"]["refusals"] = []
        if tag == "party":
            scene["ui"].update(screens=["party"], refusals=["texture po_no"])
        if tag == "arrival":
            scene["dialogue"] = dict(dialog="lev40_sithcomman", answering=False)
        if tag == "settled":
            scene["dialogue"] = (dict(dialog="lev40_saul403", entry=10, answering=True)
                                 if route == "leviathan" else dict(dialog="k_sta_jedifem", entry=4))
        frames[tag] = scene
    return frames


class Journeys(unittest.TestCase):
    def test_arrival(self):
        for route in j.ROUTES:
            for mode in j.MODES:
                frames = fixtures(route, mode)
                report = j.verify(route, mode, frames)
                self.assertEqual(report["party_warnings"], ["texture po_no"] if route == "forge" else [])
                self.assertRaises(ValueError, j.verify, route,
                                  "ja" if mode == "classic" else "classic", frames)
                frames["settled"]["lifecycle"]["installs"][0]["arrival"] = "wrong"
                self.assertRaises(ValueError, j.verify, route, mode, frames)

    def test_missing_dialogue(self):
        for key, value in (("answering", False), ("entry", 9), ("dialog", "wrong")):
            frames = fixtures("leviathan", "classic")
            frames["settled"]["dialogue"][key] = value
            self.assertRaises(ValueError, j.verify, "leviathan", "classic", frames)

    def test_party_and_simulation(self):
        for tag, field, key, value in (("party", "ui", "screens", []),
                                        ("party", "ui", "refusals", ["texture missing"]),
                                        ("loaded", "sim", "script_faults", ["problem"]),
                                        ("ramp", "cheats", "used", True),
                                        ("settled", "lifecycle", "loading_screen", True)):
            frames = fixtures("forge", "ja")
            frames[tag][field][key] = value
            self.assertRaises(ValueError, j.verify, "forge", "ja", frames)

    def test_extract_forward_only(self):
        header = struct.pack("<4sIII", b"KJKR", 72, 125, 9) + b"ebo_m12aa" + bytes(8)
        move = bytes.fromhex("0800010000") + struct.pack("<hh", 5, -89) + b"\0\0\x7f" + bytes(20)
        sequence = header + move*1153 + move[:-4] + struct.pack("<I", 1) + bytes.fromhex("000c01ffff0800010000")
        ja = j.forge_moves(sequence, "ja")
        self.assertEqual(ja.count("8ms w yaw"), 1154)
        self.assertTrue(j.forge_moves(sequence, "classic").startswith(ja + ";320ms"))
        self.assertRaises(ValueError, j.forge_moves, sequence[:-10], "ja")
        self.assertRaises(ValueError, j.forge_moves, sequence.replace(move, bytes(32)), "classic")


if __name__ == "__main__":
    unittest.main()
