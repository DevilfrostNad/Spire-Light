import json
import tempfile
import unittest
from pathlib import Path

from compare_fg import TARGETS, compare


def save(path, name, data):
    (path / (name + ".json")).write_text(json.dumps(data), encoding="utf-8")


def change(path, name, keys, value):
    data = current = json.loads((path / (name + ".json")).read_text(encoding="utf-8"))
    for key in keys[:-1]:
        current = current[key]
    current[keys[-1]] = value
    save(path, name, data)


def capture(path, enabled, nested=False):
    path.mkdir(exist_ok=True)
    script = "wait world; camera 1 2 3 4 5 6; wait 5s; dump start; wait 8s; dump end; quit"
    args = ["--profile", "private.toml", "play", "--stage", "end_m01aa", "--size", "1280x720",
            "--cmds", script]
    adapter = {"name": "GPU", "driver": "1", "backend": "Vulkan"}
    save(path, "run", dict(args=args, mode="classic", detail="off", portraits="on", sha256="a" * 64))
    save(path, "settings", {"game.combat_mode": "kjk.kotor.classic_rtwp", "game.saber_rules": "advanced",
                           "display.frame_gen": "fsr3" if enabled else "off", "display.msaa": "fsr_quality",
                           "display.size": "1280x720", "display.frame_limit": "0", "display.vsync": "false",
                           "display.preset": "custom", "host.id": str(enabled)})
    run = "run-on" if enabled else "run-off"
    if nested:
        path = path / "home" / "logs" / run
        path.mkdir(parents=True)
    (path / ("kjk.log" if nested else "console.txt")).write_text(
        "INFO Spire Light layer guard active\n", encoding="utf-8")
    save(path, "manifest", dict(headless=False, mods=dict(file="private.toml", rev=0), git="abc",
                                profile="release", script=script, games=[dict(game="k1", root="K1", fingerprint=None)],
                                run=run, render_adapter=adapter))
    for end, name in enumerate(("start", "end")):
        frames = (480 if enabled else 640) * end
        fg = dict(supported=True, presenter_attached=enabled, wanted=enabled, failures=0, reason=None,
                  state="ready" if enabled else "disabled", action="generate" if enabled else "disabled",
                  generated_frames=50 + 479 * end if enabled else 0, reset_frames=2 + end if enabled else 0,
                  bypass_frames=20 if enabled else 0, presented_fps=112.5 if enabled else None,
                  present_p95_ms=10 if enabled else None)
        latency = {"method": "test", "frame_gen": enabled,
                   "present_fg_on" if enabled else "present_fg_off": {"count": 100 + frames, "p95": 36 if enabled else 18}}
        facts = dict(display=dict(mode="Windowed", physical=[1280, 720], frame_limit=None, present="AutoNoVsync",
                                  antialias="fsr_quality"), render_adapter=adapter, camera_frame={"view": [0, 90, 0]},
                     reshade={"loaded": False}, sim=dict(module="end_m01aa", source="live", script_faults=[],
                                                         tick=600 + end * 1000, dropped_ms=10 + enabled * end * 12),
                     duel=dict(rules="advanced"), rtwp=dict(mode="kjk.kotor.classic_rtwp"),
                     photo=dict(on=False), ui=dict(screens=[]), pipelines=dict(total=6, failed=0, waiting=0),
                     external_upscalers=dict(optiscaler=False, dlss_fg=False, dlss_nr=False),
                     fsr=dict(state="ready", holds_context=True, failures=0, fallback=None),
                     frame_gen=fg, latency=latency,
                     vitals=dict(frames=frames, frame_ms=dict(p50=12, p95=16, p99=20, max=26)))
        save(path, name, dict(elapsed_ms=6200 + 8000 * end, frame=400 + frames, facts=facts))


class CompareFG(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.off, self.on = Path(temp.name) / "baseline", Path(temp.name) / "trial"
        capture(self.off, False)
        capture(self.on, True)

    def test_interval_and_rolling_values_are_distinct(self):
        pair = compare(self.off, self.on)
        self.assertEqual((pair["off"]["base_fps"], pair["on"]["base_fps"]), (80, 60))
        self.assertEqual(pair["base_change_pct"], -25)
        self.assertEqual(pair["latency_change_ms"], 18)
        self.assertIsNone(pair["off"]["presented_fps"])
        self.assertEqual(pair["on"]["presented_fps"], 112.5)
        self.assertEqual(pair["on"]["generated"], 479)
        self.assertEqual(pair["on"]["resets"], 1)
        self.assertEqual(pair["on"]["dropped_ms"], 12)
        self.assertTrue(pair["guard_marker"])
        self.assertNotIn("private.toml", json.dumps(pair))

    def test_target_uses_base_and_percentiles(self):
        for fps in TARGETS:
            self.assertEqual(compare(self.off, self.on, fps)["on"]["meets_target"], fps <= 60)
        for fps in (0, 59, 144, True):
            with self.assertRaises(ValueError):
                compare(self.off, self.on, fps)
        for key, value in (("p95", 17), ("p99", 34)):
            capture(self.on, True)
            change(self.on, "end", ("facts", "vitals", "frame_ms", "max"), 40)
            change(self.on, "end", ("facts", "vitals", "frame_ms", key), value)
            self.assertFalse(compare(self.off, self.on)["on"]["meets_target"])

    def test_reject_incomparable_or_incomplete_sessions(self):
        for name, keys, value in (
            ("manifest", "headless", True), ("manifest", "mods/rev", 1), ("manifest", "run", "run-off"),
            ("run", "mode", "ja"), ("run", "detail", "people"), ("run", "sha256", "b" * 64),
            ("settings", "display.preset", "high"), ("settings", "display.msaa", "taa"),
            ("settings", "display.size", "1920x1080"), ("settings", "display.frame_gen", "off"),
            ("start", "facts/sim/module", "tar_m02ac"), ("end", "facts/duel/rules", "ja"),
            ("end", "facts/display/physical", [1920, 1080]), ("start", "facts/pipelines/waiting", 2),
            ("end", "facts/fsr/fallback", "taa"), ("start", "facts/external_upscalers/optiscaler", True),
            ("end", "facts/frame_gen/generated_frames", 50), ("end", "facts/frame_gen/reset_frames", 1),
            ("end", "facts/frame_gen/bypass_frames", 21), ("start", "facts/frame_gen/action", "unfocused"),
            ("start", "facts/frame_gen/state", "starting"), ("end", "facts/frame_gen/failures", 1),
            ("end", "facts/frame_gen/presented_fps", None), ("start", "facts/frame_gen/supported", False),
            ("end", "facts/latency/present_fg_on/p95", None), ("end", "facts/latency/frame_gen", False),
            ("end", "facts/vitals/frames", 10), ("end", "facts/vitals/frame_ms/p99", float("nan")),
            ("end", "elapsed_ms", 11000), ("end", "frame", False),
        ):
            with self.subTest(name=name, keys=keys):
                capture(self.on, True)
                change(self.on, name, keys.split("/"), value)
                with self.assertRaises(ValueError):
                    compare(self.off, self.on)

    def test_reject_reversed_pair_and_dirty_baseline(self):
        with self.assertRaises(ValueError):
            compare(self.on, self.off)
        change(self.off, "start", ("facts", "frame_gen", "generated_frames"), 1)
        with self.assertRaises(ValueError):
            compare(self.off, self.on)

    def test_guard_marker_in_engine_log_and_nested_capture(self):
        nested = self.on.parent / "guard-off"
        capture(nested, True, nested=True)
        self.assertTrue(compare(self.off, nested)["guard_marker"])
        (nested / "home" / "logs" / "run-on" / "kjk.log").write_text("no marker", encoding="utf-8")
        with self.assertRaises(ValueError):
            compare(self.off, nested)

    def test_partial_exports_must_match_engine_log(self):
        nested = self.on.parent / "copied"
        capture(nested, True, nested=True)
        end = nested / "home" / "logs" / "run-on" / "end.json"
        (nested / "end.json").write_bytes(end.read_bytes())
        self.assertEqual(compare(self.off, nested)["on"]["frames"], 480)
        change(nested, "end", ("frame",), 1)
        with self.assertRaises(ValueError):
            compare(self.off, nested)

    def test_ja_requires_corresponding_rules_and_hud(self):
        for path in (self.off, self.on):
            change(path, "run", ("mode",), "ja")
            for key in ("game.combat_mode", "game.saber_rules"):
                change(path, "settings", (key,), "ja")
            for name in ("start", "end"):
                change(path, name, ("facts", "rtwp", "mode"), None)
                change(path, name, ("facts", "duel", "rules"), "ja")
        self.assertEqual(compare(self.off, self.on)["mode"], "ja")
        change(self.on, "end", ("facts", "rtwp", "mode"), "kjk.kotor.classic_rtwp")
        with self.assertRaises(ValueError):
            compare(self.off, self.on)

    def test_taa_without_fsr_context(self):
        for path in (self.off, self.on):
            change(path, "settings", ("display.msaa",), "taa")
            for name in ("start", "end"):
                change(path, name, ("facts", "fsr", "holds_context"), False)
                change(path, name, ("facts", "display", "antialias"), "taa")
        self.assertEqual(compare(self.off, self.on)["aa"], "taa")


if __name__ == "__main__":
    unittest.main()
