"""Synthetic coverage for the campaign render checks. No game files needed."""
import json
from pathlib import Path
import shutil
import struct
import tempfile
import unittest
from unittest.mock import patch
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
    return dict(lifecycle=dict(first=dict(module="test"), loading_screen=False, installing=None,
                               declined=[], installs=[]), ui=dict(screens=[]),
                sim=dict(module="test", hash=f"{tick:064x}", tick=tick, cap_hits=0, dropped_ms=0, script_faults=[]),
                scene=dict(name="play test in test", meshes=1, materials=2,
                           **{key: [] for key in c.ISSUES}),
                rtwp=dict(me=dict(hp=1, locomotion=locomotion, rig=rig), mode=combat, paused=False),
                cheats=dict(used=False), pipelines=dict(total=1, failed=0, waiting=0))


class Loads(unittest.TestCase):
    def test_batch_store(self):
        with tempfile.TemporaryDirectory() as temp:
            top = Path(temp).resolve()
            saves = top / "saves"
            paths = [top / name for name in ("player", "K1", "K2", "JA", "profile")] + [{}]
            for slot in ("k1-01", "k1-02"):
                (saves / slot).mkdir(parents=True)
                for name in ("save.kjkv", "meta.json"):
                    (saves / slot / name).write_bytes(b"fixture")
            live = top / "unrelated-store"
            live.mkdir()
            (live / "keep").touch()
            calls = []

            def player(cmd, *, cwd, env, **kwargs):
                mode = "ja" if "KJK_JA" in env else "classic"
                slot = cmd[cmd.index("--load") + 1]
                store = Path(env["KJK_STORE"])
                self.assertTrue(store.is_dir())
                self.assertTrue(store.is_relative_to(cwd.parent))
                self.assertNotEqual(store, live)
                for key in ("KJK_HOME", "KJK_SAVES", "KJK_SETTINGS"):
                    self.assertTrue(Path(env[key]).is_relative_to(cwd))
                calls.append((cwd, store, mode))
                (store / "cached").touch()
                log = cwd / "home/logs/first"
                log.mkdir(parents=True)
                (log / "kjk.log").write_text("The profile has 2 mods.")
                for name in ("manifest.json", "loaded.json", "settled.json", "scene.png"):
                    (log / name).write_bytes(b"fixture")
                self.assertTrue((cwd / "saves" / slot / "save.kjkv").exists())

            def batch(name, shared, fail=False):
                calls.clear()
                out = top / name
                out.mkdir()
                args = ["render_loads", "--out", str(out), "--install", str(top),
                        "--chain", str(top), "--sha256", "fixture", "--retry-warmup"]
                if shared:
                    args.append("--shared-cache")
                results = [ValueError("broken")] if fail else [c.WarmingUp("warm"), {}, {}, {}, {}]
                with patch("sys.argv", args), patch.object(render, "prepare", return_value=paths), \
                        patch.dict(render.os.environ, {"KJK_STORE": str(live)}), \
                        patch.object(render, "SLOTS", {"k1-01", "k1-02"}), \
                        patch.object(render.subprocess, "run", side_effect=player), \
                        patch.object(render, "check", side_effect=results), patch("builtins.print"):
                    if fail:
                        self.assertRaisesRegex(ValueError, "broken", render.main)
                    else:
                        render.main()
                self.assertEqual(len(calls), 1 if fail else 5)
                for cwd, store, mode in calls:
                    self.assertEqual(store.exists(), not shared)
                    if shared:
                        self.assertEqual(store.name, mode)
                    self.assertEqual(json.loads((cwd / "run.json").read_bytes()).get("shared_cache", False), shared)
                    self.assertTrue((cwd / "scene.png").exists())
                    self.assertTrue(list((cwd / "saves").glob("*/save.kjkv")))
                self.assertFalse(list(out.glob("kjk-cache-*")))
                self.assertTrue((live / "keep").exists())
                return len({store for _, store, _ in calls})

            self.assertEqual(batch("isolated", False), 5)
            self.assertEqual(batch("shared", True), 2)
            self.assertEqual(batch("failed", True, fail=True), 1)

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

            pack = sl / "User/Addons/sl-container-sounds"
            source = render.ROOT / "installer/mods/containers"
            for name in ("mod.toml", "records/containers.rec.toml"):
                (pack / name).parent.mkdir(parents=True, exist_ok=True)
                shutil.copyfile(source / name, pack / name)
            extra = ('[[layers]]\nkind="mod_folder"\nname="sl-container-sounds"\n'
                     'path="../Addons/sl-container-sounds"\n')
            self.assertRaises(ValueError, render.profile_path, sl, True)
            profile.write_text(data + extra)
            self.assertRaises(ValueError, render.profile_path, sl, False)
            self.assertEqual(render.prepare(sl, chain, root / "sound", sha, container_sounds=True)[4], profile)
            profile.write_text(data + extra + 'enabled=false\n')
            self.assertRaises(ValueError, render.profile_path, sl, True)
            self.assertEqual(render.profile_path(sl, False), profile)
            profile.write_text(data + extra)
            for name in ("records/extra.toml", "override"):
                (pack / name).touch()
                self.assertRaises(ValueError, render.profile_path, sl, True)
                (pack / name).unlink()
            for name in ("mod.toml", "records/containers.rec.toml"):
                (pack / name).write_bytes(b"edited")
                self.assertRaises(ValueError, render.profile_path, sl, True)
                shutil.copyfile(source / name, pack / name)

    def test_mod_count(self):
        two, three = "INFO ... The profile has 2 mods.", "INFO ... The profile has 3 mods."
        render.verify_mod_count([two], False)
        render.verify_mod_count(["other", three, three], True)
        for lines in ([], [two], [two, three]):
            self.assertRaises(ValueError, render.verify_mod_count, lines, True)
        self.assertRaises(ValueError, render.verify_mod_count, [three], False)

    def test_write_report(self):
        with tempfile.TemporaryDirectory() as temp:
            path = Path(temp) / "checked-loads.json"
            args = ["check_loads.py", "--scenes", temp, "--saves", temp, "--write-report",
                    "--retry-warmup"]
            rows = [{"slot": "k1-01", "mode": "classic", "retried": True, "frame_sha256": "a" * 64}]
            with patch("sys.argv", args), patch.object(c, "compare", return_value=rows) as compare:
                c.main()
                compare.assert_called_once_with(path.parent.resolve(), path.parent.resolve(), retry_warmup=True)
                self.assertEqual(json.loads(path.read_bytes()), rows)
                self.assertRaises(FileExistsError, c.main)
            with patch("sys.argv", args), patch.object(c, "compare", side_effect=ValueError("incomplete")):
                path.unlink()
                self.assertRaises(ValueError, c.main)
                self.assertFalse(path.exists())

    def test_bad_state(self):
        for topic, key, wrong in (("sim", "module", "bad"), ("pipelines", "failed", 1),
                                  ("sim", "cap_hits", -1), ("sim", "cap_hits", False),
                                  ("sim", "dropped_ms", None), ("sim", "dropped_ms", 0.1),
                                  ("sim", "script_faults", [1]), ("sim", "script_faults", None),
                                  ("rtwp", "paused", True), ("cheats", "used", True),
                                  ("pipelines", "waiting", 1), ("scene", "meshes", 0)):
            facts = dump("classic", 1)
            facts[topic][key] = wrong
            self.assertRaises(ValueError, c.state, facts, "test", "classic")
        self.assertRaises(ValueError, c.state, dump("ja", 1), "test", "classic")

    def test_transition(self):
        facts = dump("classic", 10)
        facts["lifecycle"]["first"]["module"] = "ebo_m40aa"
        self.assertRaises(ValueError, c.destination, facts, "ebo_m40aa", "k1-14")
        facts["lifecycle"]["installs"] = [dict(module="lev_m40aa", arrival="lev40_wptorturecs")]
        self.assertEqual(c.destination(facts, "ebo_m40aa", "k1-14"), "lev_m40aa")
        facts["ui"]["screens"] = ["loading"]
        self.assertRaises(ValueError, c.destination, facts, "ebo_m40aa", "k1-14")
        self.assertNotEqual(c.script("k1-14"), c.SCRIPT)

    def test_shader_sources(self):
        for guarded in (False, True):
            with self.subTest(guarded=guarded), tempfile.TemporaryDirectory() as temp:
                root = Path(temp).resolve()
                folder = root / "shader"
                folder.mkdir()
                sources = render.shader_sources(guarded)
                self.assertEqual(len(sources), 4 if guarded else 1)
                self.assertIn(b"const SPIRE_ROOM_GUARD: bool = true;", sources[render.AMBIENT])
                self.assertIn(b"const SPIRE_METAL_FILL: bool = false;", sources[render.AMBIENT])
                for name, body in sources.items():
                    (folder / name).write_bytes(body)
                settings = root / "settings.json"
                settings.write_text(json.dumps(render.GUARDED))
                log = [f"INFO kjk_game::shader_checks: KJK_SHADER_DIR: the shaders it holds are read from {folder}"]
                active = ["INFO game_render::legacy_blend: Spire Light layer guard active"]
                self.assertRaises(ValueError, render.verify_shaders, root, log, True)
                self.assertRaises(ValueError, render.verify_shaders, root, log + active, False)
                if guarded:
                    log += active
                render.verify_shaders(root, log, guarded)
                for bad in ([log[0] + "2", *log[1:]], log * 2, log + ["Failed to process shader"]):
                    self.assertRaises(ValueError, render.verify_shaders, root, bad, guarded)
                if guarded:
                    settings.write_text(json.dumps({**render.GUARDED, "display.msaa": "off"}))
                    self.assertRaises(ValueError, render.verify_shaders, root, log, True)
                    settings.write_text(json.dumps(render.GUARDED))
                (folder / render.AMBIENT).write_bytes(b"edited")
                self.assertRaises(ValueError, render.verify_shaders, root, log, guarded)
                (folder / render.AMBIENT).write_bytes(sources[render.AMBIENT])
                (folder / "extra.wesl").touch()
                self.assertRaises(ValueError, render.verify_shaders, root, log, guarded)

    def test_tone(self):
        cases = list(render.tone_cases())
        self.assertEqual(len({name for name, _, _ in cases}), 14)
        for size in ("1280x720", "1920x1080"):
            rows = [display for _, res, display in cases if size == res]
            self.assertEqual(len(rows), 7)
            self.assertEqual(rows[1], rows[5])
            self.assertEqual(rows[1], rows[6])
            for i in (0, 2, 3, 4):
                self.assertEqual(sum(v != rows[1][k] for k, v in rows[i].items()), 1)
        self.assertRaises(ValueError, c.png, frame(), "1920x1080")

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
            for key, count in (("cap_hits", 1), ("dropped_ms", 15)):
                for stage in ("loaded", "settled"):
                    target = p / (stage + ".json")
                    d = json.loads(target.read_bytes())
                    d["facts"]["sim"][key] = count
                    target.write_text(json.dumps(d))
                    if stage == "loaded":
                        with self.assertRaisesRegex(ValueError, "went backwards"):
                            c.compare(root, saves, {"k1-01"})
                row = c.check(p, saves, "k1-01", "ja")
                self.assertEqual(row["timing"][key], {"at_load": count, "during_sample": 0})
                d["facts"]["sim"][key] += 2
                target.write_text(json.dumps(d))
                row = c.check(p, saves, "k1-01", "ja")
                self.assertEqual(row["timing"][key], {"at_load": count, "during_sample": 2})
            # Keep the first capture. A second attempt is eligible only after a
            # complete first run with pending shaders and no other failure.
            retry = root / ("retry-" + p.name)
            shutil.copytree(p, retry)
            for stage in ("loaded", "settled"):
                target = p / (stage + ".json")
                old = target.read_bytes()
                d = json.loads(old)
                d["facts"]["pipelines"]["waiting"] = 1
                target.write_text(json.dumps(d))
                self.assertRaises(c.WarmingUp, c.check, p, saves, "k1-01", "ja")
                self.assertRaises(ValueError, c.compare, root, saves, {"k1-01"})
                rows = c.compare(root, saves, {"k1-01"}, retry_warmup=True)
                self.assertNotIn("retried", rows[0])
                self.assertIs(rows[1]["retried"], True)
                other = retry / target.name
                other.write_text(json.dumps(d))
                self.assertRaises(ValueError, c.compare, root, saves, {"k1-01"}, retry_warmup=True)
                other.write_bytes(old)
                d["facts"]["sim"]["script_faults"] = ["test error"]
                target.write_text(json.dumps(d))
                with self.assertRaisesRegex(ValueError, "Script failures"):
                    c.compare(root, saves, {"k1-01"}, retry_warmup=True)
                d["facts"]["sim"]["script_faults"] = []
                d["facts"]["pipelines"]["failed"] = 1
                target.write_text(json.dumps(d))
                self.assertRaises(ValueError, c.compare, root, saves, {"k1-01"}, retry_warmup=True)
                target.write_bytes(old)
            self.assertNotIn("retried", c.compare(root, saves, {"k1-01"}, retry_warmup=True)[1])


if __name__ == "__main__":
    unittest.main()
