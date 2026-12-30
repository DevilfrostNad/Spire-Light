"""Synthetic coverage for the campaign render checks. No game files needed."""
import json
from pathlib import Path
import struct
import tempfile
import unittest
import zlib

import check_loads as c
import render_loads as render


def chunk(tag, data):
    return struct.pack(">I", len(data)) + tag + data + struct.pack(">I", zlib.crc32(tag + data))


def frame():
    return (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">II5B", 1280, 720, 8, 0, 0, 0, 0))
            + chunk(b"IDAT", zlib.compress(bytes(1281 * 720))) + chunk(b"IEND", b""))


def dump(mode, tick):
    combat, locomotion, rig = c.MODES[mode]
    return dict(sim=dict(module="test", hash=f"{tick:064x}", tick=tick),
                scene=dict(name="play test in test", meshes=1, materials=2,
                           **{key: [] for key in c.ISSUES}),
                rtwp=dict(me=dict(hp=1, locomotion=locomotion, rig=rig), mode=combat, paused=False),
                cheats=dict(used=False), pipelines=dict(total=1, failed=0, waiting=0))


class Loads(unittest.TestCase):
    def test_installed_profile(self):
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp).resolve()
            sl, chain, out = root / "install", root / "chain", root / "captures"
            app = sl / "App"
            for name in ("K1", "K2"):
                (root / name).mkdir()
                (root / name / "chitin.key").touch()
            (root / "JA/GameData/base").mkdir(parents=True)
            (root / "JA/GameData/base/assets0.pk3").touch()
            (app / "Engine").mkdir(parents=True)
            (app / "Engine/kjk.exe").write_bytes(b"fixture")
            sha = render.hashlib.sha256(b"fixture").hexdigest()
            (app / "install.json").write_text(json.dumps(
                dict(K1=str(root / "K1"), K2=str(root / "K2"), PlayerSHA=sha)))
            (sl / "User/profiles").mkdir(parents=True)
            (sl / "User/settings.json").write_text(json.dumps({"install.ja": str(root / "JA")}))
            chain.mkdir()
            (chain / "summary.json").write_text('{"hybrid":false,"routes_met":29,"slots":19}')
            data = 'game="k1"\n[[layers]]\nkind="install"\n'
            for name in ("spire-light-full", "spire-light-dantooine-haze"):
                (app / "Mods" / name).mkdir(parents=True)
                data += f'[[layers]]\nkind="mod_folder"\nname="{name}"\npath="../../App/Mods/{name}"\n'
            profile = sl / "User/profiles/spire-session.toml"
            profile.write_text(data + '[[layers]]\nkind="override"\n')
            self.assertRaises(ValueError, render.prepare, sl, chain, out, sha)
            profile.write_text(data)
            self.assertRaises(ValueError, render.prepare, sl, chain, out, "0" * 64)
            for path in (chain / "bad", sl / "bad", root / "JA/bad", root / "K1/bad"):
                self.assertRaises(ValueError, render.prepare, sl, chain, path, sha)
            self.assertEqual(render.prepare(sl, chain, out, sha)[4], profile)
            self.assertRaises(ValueError, render.prepare, sl, chain, out, sha)

    def test_bad_state(self):
        for topic, key, wrong in (("sim", "module", "bad"), ("pipelines", "failed", 1),
                                  ("rtwp", "paused", True), ("cheats", "used", True),
                                  ("pipelines", "waiting", 1), ("scene", "meshes", 0)):
            facts = dump("classic", 1)
            facts[topic][key] = wrong
            self.assertRaises(ValueError, c.state, facts, "test", "classic")
        self.assertRaises(ValueError, c.state, dump("ja", 1), "test", "classic")

    def test_truncated_frame(self):
        data = frame()
        c.png(data)
        for bad in (b"", data[:-1], data + b"x", data[:40] + b"bad" + data[43:]):
            self.assertRaises(ValueError, c.png, bad)

    def test_pair(self):
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp).resolve()
            saves = root / "saves"
            for mode in c.MODES:
                p = root / f"stage-base-{mode}-01"
                p.mkdir()
                for path in (saves, p / "saves"):
                    (path / "k1-01").mkdir(parents=True, exist_ok=True)
                    (path / "k1-01/meta.json").write_text('{"module":"test"}')
                    (path / "k1-01/save.kjkv").write_bytes(b"synthetic")
                for tag, tick in (("loaded", 1), ("settled", 2)):
                    facts = dump(mode, tick)
                    facts["scene"]["missing_textures"] = ["test"]
                    (p / (tag + ".json")).write_text(json.dumps({"facts": facts}))
                (p / "manifest.json").write_text(json.dumps(dict(
                    mods={"file": "test.toml"}, script=c.SCRIPT, headless=True)))
                args = ["--profile", "test.toml", "--load", "k1-01", "--headless", "--size",
                        "1280x720", "--cmds", c.SCRIPT]
                (p / "run.json").write_text(json.dumps(
                    dict(mode=mode, args=args, detail=c.DETAIL, portraits="on")))
                (p / "scene.png").write_bytes(frame())
                (p / "evidence.txt").write_text("INFO pipelines: 12 stand-ins\nSpire Light detail test\n")
            rows = c.compare(root, saves, {"k1-01"})
            self.assertEqual(len(rows), 2)
            self.assertEqual(rows[1]["issues"]["missing_textures"], 1)
            for name, bad in (("scene.png", b"bad"), ("evidence.txt", b"ERROR"),
                              ("evidence.txt", b"Spire Light detail test\nruns on stand-ins"),
                              ("saves/k1-01/save.kjkv", b"changed"),
                              ("settled.json", (p / "loaded.json").read_bytes())):
                old = (p / name).read_bytes()
                (p / name).write_bytes(bad)
                self.assertRaises(ValueError, c.compare, root, saves, {"k1-01"})
                (p / name).write_bytes(old)
            self.assertRaises(ValueError, c.compare, root, saves)


if __name__ == "__main__":
    unittest.main()
