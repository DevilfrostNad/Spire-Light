"""An offline synthetic fixture, no executable or game is run."""
import hashlib
import importlib.util
from pathlib import Path
import struct
import tempfile
import unittest

from build_qa import HORDE, HORDE_SHA, OBSERVE, OBSERVE_SHA, PACE, PACE_SHA, PRERAID, PRERAID_SHA
from build_qa import APPROACH, APPROACH_SHA, NEXT, NEXT_SHA, ROOT, ROUND, ROUND_SHA, STEER, STEER_SHA, TRACE, TRACE_SHA, rules
from run_chain import count_experiments, verify_binary


class CampaignBuild(unittest.TestCase):
    def test_trace_build(self):
        self.assertEqual(hashlib.sha256(TRACE.read_bytes().replace(b"\r\n", b"\n")).hexdigest(), TRACE_SHA)
        qa = rules(trace=True)
        self.assertEqual(qa.SPIRE, rules().SPIRE + ".trace." + TRACE_SHA[:12])
        self.assertEqual(qa.FEATURES, rules().FEATURES)

    def test_next_build(self):
        blob = NEXT.read_bytes().replace(b"\r\n", b"\n")
        self.assertEqual(hashlib.sha256(blob).hexdigest(), NEXT_SHA)
        self.assertEqual([s for s in blob.splitlines() if s.startswith(b"+++ ")],
                         [b"+++ b/crates/sim/src/script/mod.rs"])
        self.assertIn(b'var("KJK_SPIRE_K1_NEXT").as_deref() != Ok("1")', blob)
        self.assertNotIn(b"INSTRUCTION_BUDGET", blob)
        self.assertEqual(rules(next_candidate=True).SPIRE, rules(trace=True).SPIRE + ".next." + NEXT_SHA[:12])

    def test_round_build(self):
        blob = ROUND.read_bytes().replace(b"\r\n", b"\n")
        self.assertEqual(hashlib.sha256(blob).hexdigest(), ROUND_SHA)
        self.assertEqual([s for s in blob.splitlines() if s.startswith(b"+++ ")],
                         [b"+++ b/crates/combat_rtwp/src/rounds.rs"])
        self.assertFalse(any(s.startswith(b"-") and not s.startswith(b"--- ") for s in blob.splitlines()))
        self.assertEqual(blob.count(b'var("KJK_SPIRE_ROUTE_TRACE")'), 3)
        self.assertEqual(rules(rounds=True).SPIRE, rules(next_candidate=True).SPIRE + ".round." + ROUND_SHA[:12])

    def test_steer_build(self):
        blob = STEER.read_bytes().replace(b"\r\n", b"\n")
        self.assertEqual(hashlib.sha256(blob).hexdigest(), STEER_SHA)
        self.assertEqual([s for s in blob.splitlines() if s.startswith(b"+++ ")],
                         [b"+++ b/crates/sim/src/world/minds.rs"])
        self.assertFalse(any(s.startswith(b"-") and not s.startswith(b"--- ") for s in blob.splitlines()))
        self.assertEqual(blob.count(b'var("KJK_SPIRE_ROUTE_TRACE")'), 1)
        self.assertIn(b"spire-qa walker", blob)
        self.assertIn(b"walk.arrived_beside", blob)
        self.assertIn(b"straight_with_rules", blob)
        self.assertNotIn(b"walker.as_mut()", blob)
        self.assertEqual(rules(steer=True).SPIRE, rules(rounds=True).SPIRE + ".steer." + STEER_SHA[:12])

    def test_approach_is_qa_only(self):
        blob = APPROACH.read_bytes().replace(b"\r\n", b"\n")
        self.assertEqual(hashlib.sha256(blob).hexdigest(), APPROACH_SHA)
        self.assertEqual([s for s in blob.splitlines() if s.startswith(b"+++ ")],
                         [b"+++ b/crates/sim/src/world/minds.rs", b"+++ b/crates/sim/src/walk.rs"])
        self.assertFalse(any(s.startswith(b"-") and not s.startswith(b"--- ") for s in blob.splitlines()))
        for guard in (b'var("KJK_SPIRE_K1_APPROACH").as_deref() == Ok("1")', b"ground_nav && !held_still",
                      b"walk.waypoint.is_none() && walk.since_ms > now", b"keeps_to_through_profile",
                      b"ways.walls(face)", b"passable(level, index, ways.door(index))", b"straight_with_rules"):
            self.assertIn(guard, blob)
        self.assertEqual(rules(approach=True).SPIRE, rules(steer=True).SPIRE + ".approach." + APPROACH_SHA[:12])

    def test_edge_probes_stay_on_the_approach_circle(self):
        import math
        import re
        patch = APPROACH.read_text(encoding="utf-8")
        self.assertIn('var("KJK_SPIRE_K1_EDGE").as_deref() == Ok("1")', patch)
        self.assertIn("if angle != 0 && !side", patch)
        self.assertIn("math::flat_distance(at, p) * UNIT > 1.0", patch)
        self.assertIn("ways.door(index).state != 0", patch)
        self.assertIn("ways.leads_out(math::scale(stop, UNIT))", patch)
        pairs = re.findall(r"\((-?\d+), (0\.\d+), (-?0\.\d+)\)", patch)
        self.assertEqual([int(a) for a, _, _ in pairs], [8, -8, 16, -16])
        for angle, c, s in pairs:
            radians = math.radians(int(angle))
            self.assertAlmostEqual(float(c), math.cos(radians), places=6)
            self.assertAlmostEqual(float(s), math.sin(radians), places=6)
            # At the observed 2.40 m separation, the approach ring is
            # 5 cm inside the requested 1.80 m. No sample exceeds 1 m.
            self.assertLess(math.hypot(2.40 - 1.75 * float(c), 1.75 * float(s)), 1.0)

    def test_horde_trace_is_qa_only(self):
        blob = HORDE.read_bytes().replace(b"\r\n", b"\n")
        self.assertEqual(hashlib.sha256(blob).hexdigest(), HORDE_SHA)
        self.assertEqual(rules(horde=True).SPIRE, rules(pace=True).SPIRE + ".horde." + HORDE_SHA[:12])
        self.assertEqual([s for s in blob.splitlines() if s.startswith(b"+++ ")],
                         [b"+++ b/crates/sim/src/script/engine.rs"])
        self.assertFalse(any(s.startswith(b"-") and not s.startswith(b"--- ") for s in blob.splitlines()))
        for guard in (b"KJK_SPIRE_ROUTE_TRACE", b"KJK_SPIRE_HORDE_TRACE", b"K_STA_HORDE", b"sta_m45ac"):
            self.assertIn(guard, blob)
        self.assertEqual(blob.count(b"set_global("), 1)
        self.assertLess(blob.index(b"set_global("), blob.index(b"spire-horde ms="))

    def test_preraid_is_local_to_one_dialogue(self):
        blob = PRERAID.read_bytes().replace(b"\r\n", b"\n")
        self.assertEqual(hashlib.sha256(blob).hexdigest(), PRERAID_SHA)
        self.assertEqual(rules(preraid=True).SPIRE, rules(horde=True).SPIRE + ".preraid." + PRERAID_SHA[:12])
        self.assertEqual([s for s in blob.splitlines() if s.startswith(b"+++ ")], [
            b"+++ b/crates/session/src/library.rs", b"+++ b/crates/sim/src/script/mod.rs",
            b"+++ b/crates/sim/src/script/dialogue.rs", b"+++ b/crates/sim/src/script/engine.rs"])
        added = b"\n".join(s[1:] for s in blob.splitlines() if s.startswith(b"+"))
        for guard in (b"KJK_SPIRE_K1_PRERAID", b"KJK_SPIRE_ROUTE_TRACE", b'arg == "--hybrid"',
                      b'arg == "--stale"', b'data.game != "k1"', b'data.name != "tar_m02aa"',
                      b'!spire_redirect_candidate(&mut alternative.ncs)', b'hash.update(&alternative.ncs.write())',
                      b'matches!(heard, Heard::Area)', b'dialog.eq_ignore_ascii_case("tar02_preraid")',
                      b'self.script.eq_ignore_ascii_case("k_def_endconv")', b'self.depth == 0',
                      b'self.event.ai == Some(caller)', b'script.eq_ignore_ascii_case("k_ai_master")',
                      b'script_var == 1011', b'spire_preraid: false'):
            self.assertIn(guard, added)
        self.assertNotIn(b"INSTRUCTION_BUDGET", blob)
        self.assertNotIn(b"programs.insert", added)

    def test_pace_is_local_to_the_hybrid_driver(self):
        blob = PACE.read_bytes().replace(b"\r\n", b"\n")
        self.assertEqual(hashlib.sha256(blob).hexdigest(), PACE_SHA)
        self.assertEqual(rules(pace=True).SPIRE, rules(observe=True).SPIRE + ".pace." + PACE_SHA[:12])
        self.assertEqual([s for s in blob.splitlines() if s.startswith(b"+++ ")],
                         [b"+++ b/crates/kjk/src/playthrough/hybrid.rs"])
        self.assertEqual([s[1:].strip() for s in blob.splitlines() if s.startswith(b"-") and not s.startswith(b"--- ")],
                         [b"if medpac_now && !self.medpac_held {"])
        for guard in (b"world.level().game() == sim::combat::passive::Game::K1", b"KJK_SPIRE_ROUTE_TRACE",
                      b"KJK_SPIRE_K1_MEDPAC", b"KJK_SPIRE_MEDPAC_FROM", b"let mut send = edge;",
                      b"elapsed >= 3000", b"elapsed >= 6000", b'spire-medpac ms='):
            self.assertIn(guard, blob)

    def test_observe_only_in_qa(self):
        blob = OBSERVE.read_bytes().replace(b"\r\n", b"\n")
        self.assertEqual(hashlib.sha256(blob).hexdigest(), OBSERVE_SHA)
        self.assertEqual(rules(observe=True).SPIRE, rules(approach=True).SPIRE + ".observe." + OBSERVE_SHA[:12])
        self.assertEqual([s for s in blob.splitlines() if s.startswith(b"+++ ")],
                         [b"+++ b/crates/sim/src/world/scripts.rs", b"+++ b/crates/combat_rtwp/src/rounds.rs"])
        for event in ("anchor", "queue", "cancel", "dispatch"):
            self.assertEqual(blob.count(b"spire-observe " + event.encode() + b" "), 1)
        self.assertIn(b'k_ptat_swoopdwn2', blob)
        self.assertIn(b'view.party.contains', blob)
        self.assertIn(b'view.seats.iter()', blob)
        added = b"\n".join(s for s in blob.splitlines() if s.startswith(b"+"))
        self.assertEqual(added.count(b'var("KJK_SPIRE_ROUTE_TRACE")'), 3)
        self.assertEqual([s[1:].strip() for s in blob.splitlines() if s.startswith(b"-") and not s.startswith(b"--- ")],
                         [b"cmd::apply_item_use("])
        self.assertEqual(blob.count(b"let status = cmd::apply_item_use("), 1)

    def test_load_marker(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp).resolve()
            (root / "one").mkdir()
            (root / "one" / "kjk.log").write_bytes(b"spire-qa k1-next skipped\r\n")
            self.assertEqual(count_experiments(root), 0)
            (root / "one" / "kjk.log").write_bytes(b"spire-qa k1-next applied\r\n" * 2)
            self.assertEqual(count_experiments(root), 2)

    def test_feature_and_version_isolation(self):
        spec = importlib.util.spec_from_file_location("prepare", ROOT / "installer/tools/prepare.py")
        prepare = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(prepare)
        qa, normal = rules(), prepare.engine
        self.assertEqual(qa.FEATURES[-1], normal.FEATURES[-1] + ",checks")
        self.assertEqual(qa.SPIRE, normal.SPIRE + "-campaign-qa")
        self.assertEqual(qa.COMMIT, normal.COMMIT)
        with tempfile.TemporaryDirectory() as tmp:
            stage = Path(tmp)
            data = bytearray(128)
            data[:2] = b"MZ"
            struct.pack_into("<I", data, 60, 80)
            data[80:86] = b"PE\0\0\x64\x86"
            data[104:106] = b"\x0b\x02"
            (stage / "kjk.exe").write_bytes(data)
            for name in qa.FILES[1:-1]:
                (stage / name).write_bytes(b"synthetic notice")
            archive = stage / "qa.zip"
            qa.pack(stage, archive)
            player = stage / "kjk.exe"
            verify_binary(player, qa.sha(player))
            with self.assertRaisesRegex(ValueError, "manifest"):
                verify_binary(player, qa.sha(player), trace=True)
            existing = stage / "check-player.bin"
            existing.write_bytes(b"keep")
            rules(trace=True).pack(stage, stage / "trace.zip")
            verify_binary(player, qa.sha(player))
            verify_binary(player, qa.sha(player), trace=True)
            with self.assertRaisesRegex(ValueError, "Engine metadata"):
                prepare.verify_player(stage / "trace.zip", standard=False)
            with self.assertRaisesRegex(ValueError, "manifest"):
                verify_binary(player, qa.sha(player), next_candidate=True)
            rules(next_candidate=True).pack(stage, stage / "next.zip")
            verify_binary(player, qa.sha(player))
            verify_binary(player, qa.sha(player), trace=True)
            verify_binary(player, qa.sha(player), trace=True, next_candidate=True)
            with self.assertRaisesRegex(ValueError, "Engine metadata"):
                prepare.verify_player(stage / "next.zip", standard=False)
            rules(rounds=True).pack(stage, stage / "round.zip")
            verify_binary(player, qa.sha(player), trace=True, next_candidate=True)
            with self.assertRaisesRegex(ValueError, "Engine metadata"):
                prepare.verify_player(stage / "round.zip", standard=False)
            rules(steer=True).pack(stage, stage / "steer.zip")
            verify_binary(player, qa.sha(player), trace=True, next_candidate=True)
            with self.assertRaisesRegex(ValueError, "Engine metadata"):
                prepare.verify_player(stage / "steer.zip", standard=False)
            with self.assertRaisesRegex(ValueError, "manifest"):
                verify_binary(player, qa.sha(player), trace=True, angled=True)
            rules(approach=True).pack(stage, stage / "approach.zip")
            verify_binary(player, qa.sha(player), trace=True, angled=True)
            verify_binary(player, qa.sha(player), trace=True, next_candidate=True)
            with self.assertRaisesRegex(ValueError, "Engine metadata"):
                prepare.verify_player(stage / "approach.zip", standard=False)
            rules(observe=True).pack(stage, stage / "observe.zip")
            verify_binary(player, qa.sha(player), trace=True, angled=True)
            verify_binary(player, qa.sha(player), trace=True, next_candidate=True)
            with self.assertRaisesRegex(ValueError, "Engine metadata"):
                prepare.verify_player(stage / "observe.zip", standard=False)
            rules(pace=True).pack(stage, stage / "pace.zip")
            verify_binary(player, qa.sha(player), trace=True, angled=True)
            verify_binary(player, qa.sha(player), trace=True, next_candidate=True)
            with self.assertRaisesRegex(ValueError, "Engine metadata"):
                prepare.verify_player(stage / "pace.zip", standard=False)
            rules(horde=True).pack(stage, stage / "horde.zip")
            verify_binary(player, qa.sha(player), trace=True, angled=True)
            verify_binary(player, qa.sha(player), trace=True, next_candidate=True)
            with self.assertRaisesRegex(ValueError, "Engine metadata"):
                prepare.verify_player(stage / "horde.zip", standard=False)
            with self.assertRaisesRegex(ValueError, "manifest"):
                verify_binary(player, qa.sha(player), trace=True, preraid=True)
            rules(preraid=True).pack(stage, stage / "preraid.zip")
            for other in ({}, {"trace": True}, {"trace": True, "preraid": True},
                          {"trace": True, "angled": True}, {"trace": True, "next_candidate": True}):
                verify_binary(player, qa.sha(player), **other)
            for other in ({}, {"trace": True, "angled": True}, {"trace": True, "next_candidate": True}):
                with self.assertRaisesRegex(ValueError, "isolated preraid"):
                    verify_binary(player, qa.sha(player), preraid=True, **other)
            with self.assertRaisesRegex(ValueError, "Engine metadata"):
                prepare.verify_player(stage / "preraid.zip", standard=False)
            with self.assertRaisesRegex(ValueError, "SHA-256"):
                verify_binary(player, "0" * 64)
            (stage / "SPIRE-ENGINE.json").write_text("{}")
            with self.assertRaisesRegex(ValueError, "manifest"):
                verify_binary(player, qa.sha(player))
            with self.assertRaisesRegex(ValueError, "Engine metadata"):
                prepare.verify_player(archive, standard=False)
            self.assertEqual(existing.read_bytes(), b"keep")
            self.assertEqual(list(stage.glob(".verify-*")), [])


if __name__ == "__main__":
    unittest.main()
