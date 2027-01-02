"""Offline checks for packaging. Tests never run the synthetic PE header."""
from contextlib import redirect_stderr, redirect_stdout
import hashlib
import io
import json
from pathlib import Path
import struct
import tempfile
import unittest
from unittest.mock import patch
import zipfile

import build


class WindowsPlayer(unittest.TestCase):
    def setUp(self):
        self.home = Path(self.enterContext(tempfile.TemporaryDirectory())).resolve()
        self.stage = self.home / "payload"
        self.stage.mkdir()
        dos = bytearray(128)
        dos[:2] = b"MZ"
        struct.pack_into("<I", dos, 60, 80)
        dos[80:86] = b"PE\0\0\x64\x86"
        dos[104:106] = b"\x0b\x02"
        self.exe = self.stage / "kjk.exe"
        self.exe.write_bytes(dos)
        for name in build.FILES[1:-1]:
            (self.stage / name).write_bytes(b"synthetic notice")

    def test_exact_package_and_provenance(self):
        for name in ("extra.mdl", "steam_api64.dll", "nvngx_dlss.dll", "game.bif", "save.sav"):
            (self.stage / name).write_bytes(b"never copied")
        first = self.home / "first.zip"
        second = self.home / "second.zip"
        build.pack(self.stage, first)
        build.pack(self.stage, second)
        self.assertEqual(first.read_bytes(), second.read_bytes())
        with zipfile.ZipFile(first) as z:
            self.assertEqual(set(z.namelist()), {"kjk.exe", "LICENSE.txt", "NOTICE.txt",
                                                 "THIRD-PARTY-LICENSES.html", "SPIRE-ENGINE.json"})
            doc = json.loads(z.read("SPIRE-ENGINE.json"))
            self.assertEqual(doc["engine"], "0.26.1")
            self.assertEqual(doc["spire"], build.SPIRE)
            self.assertEqual(doc["commit"], build.COMMIT)
            self.assertEqual(doc["sha256"], hashlib.sha256(z.read("kjk.exe")).hexdigest())
            patch_file = build.MODELS / "Spire-Light-Engine-K1-0.7.0.patch"
            patch_data = patch_file.read_bytes().replace(b"\r\n", b"\n")
            self.assertEqual(doc["patch_sha256"], hashlib.sha256(patch_data).hexdigest())

            profiles = build.PORTRAITS.read_bytes().replace(b"\r\n", b"\n")
            self.assertEqual(doc["portraits_sha256"], hashlib.sha256(profiles).hexdigest())
            detail = build.DETAIL.read_bytes().replace(b"\r\n", b"\n")
            self.assertEqual(doc["detail_sha256"], hashlib.sha256(detail).hexdigest())

            edges = build.EDGES.read_bytes().replace(b"\r\n", b"\n")
            self.assertEqual(doc["edges_sha256"], hashlib.sha256(edges).hexdigest())

    def test_combined_uses_camera_controls_speech_and_no_qa_features(self):
        for path, digest in [(build.PHOTO, build.PHOTO_SHA), (build.CONTROLS, build.CONTROLS_SHA),
                             (build.SPEECH, build.SPEECH_SHA), (build.GUARD, build.GUARD_SHA),
                             (build.PROGRESS, build.PROGRESS_SHA), (build.VOICE_CACHE, build.VOICE_CACHE_SHA),
                             (build.EQUIPMENT, build.EQUIPMENT_SHA), (build.LABELS, build.LABELS_SHA),
                             (build.CONTAINER, build.CONTAINER_SHA),
                             (build.SWAP, build.SWAP_SHA),
                             (build.PAIR, build.PAIR_SHA),
                             (build.TAP, build.TAP_SHA),
                             (build.ARROWS, build.ARROWS_SHA),
                             (build.STOCK_HEADS, build.STOCK_HEADS_SHA),
                             (build.STOCK_PEOPLE, build.STOCK_PEOPLE_SHA),
                             (build.STOCK_GEAR, build.STOCK_GEAR_SHA)]:
            self.assertEqual(hashlib.sha256(path.read_bytes().replace(b"\r\n", b"\n")).hexdigest(), digest)
        with patch.object(build, "checkout") as baseline, patch.object(build, "apply_checked") as apply:
            build.checkout_combined(self.home)
            baseline.assert_called_once_with(self.home)
            self.assertEqual([x.args[1:3] for x in apply.call_args_list],
                             [(build.PHOTO, build.PHOTO_SHA), (build.CONTROLS, build.CONTROLS_SHA),
                              (build.SPEECH, build.SPEECH_SHA), (build.GUARD, build.GUARD_SHA),
                              (build.PROGRESS, build.PROGRESS_SHA), (build.VOICE_CACHE, build.VOICE_CACHE_SHA),
                              (build.EQUIPMENT, build.EQUIPMENT_SHA), (build.LABELS, build.LABELS_SHA),
                              (build.CONTAINER, build.CONTAINER_SHA),
                              (build.SWAP, build.SWAP_SHA),
                              (build.PAIR, build.PAIR_SHA),
                              (build.TAP, build.TAP_SHA),
                              (build.ARROWS, build.ARROWS_SHA),
                              (build.STOCK_HEADS, build.STOCK_HEADS_SHA),
                              (build.STOCK_PEOPLE, build.STOCK_PEOPLE_SHA),
                              (build.STOCK_GEAR, build.STOCK_GEAR_SHA)])
        self.assertNotIn("checks", build.FEATURES[-1].split(","))
        build.pack(self.stage, self.home / "combo.zip", combined=True)
        doc = json.loads((self.stage / build.FILES[-1]).read_bytes())
        self.assertEqual(doc["spire"], "1.3.0-dev.16")
        self.assertEqual(doc["stock_gear_sha256"], build.STOCK_GEAR_SHA)
        self.assertEqual(doc["stock_people_sha256"], build.STOCK_PEOPLE_SHA)
        self.assertEqual(doc["stock_heads_sha256"], build.STOCK_HEADS_SHA)
        self.assertEqual(doc["arrows_sha256"], build.ARROWS_SHA)
        self.assertEqual(doc["tap_sha256"], build.TAP_SHA)
        self.assertEqual(doc["pair_sha256"], build.PAIR_SHA)
        self.assertEqual(doc["swap_sha256"], build.SWAP_SHA)
        self.assertEqual(doc["container_sha256"], build.CONTAINER_SHA)
        self.assertEqual(doc["labels_sha256"], build.LABELS_SHA)
        self.assertEqual(doc["equipment_sha256"], build.EQUIPMENT_SHA)
        self.assertEqual(doc["voice_cache_sha256"], build.VOICE_CACHE_SHA)
        self.assertEqual(doc["progress_sha256"], build.PROGRESS_SHA)
        self.assertEqual(doc["guard_sha256"], build.GUARD_SHA)
        self.assertEqual(doc["controls_sha256"], build.CONTROLS_SHA)
        self.assertEqual(doc["photo_sha256"], build.PHOTO_SHA)
        self.assertEqual(doc["speech_sha256"], build.SPEECH_SHA)
        self.assertEqual(doc["edges_sha256"], build.EDGES_SHA)
        with patch.object(build, "SPIRE", build.SPIRE + "-campaign-qa"), self.assertRaisesRegex(ValueError, "test build"):
            build.pack(self.stage, self.home / "wrong.zip", combined=True)

    def test_optional_clip_catalog_has_its_own_manifest_and_patch(self):
        data = build.CLIP_CATALOG.read_bytes().replace(b"\r\n", b"\n")
        self.assertEqual(hashlib.sha256(data).hexdigest(), build.CLIP_SHA)
        with patch.object(build, "checkout"), patch.object(build, "apply_checked") as apply:
            build.checkout_combined(self.home, clips=True)
            self.assertEqual(apply.call_args_list[-2].args[1], build.STOCK_GEAR)
            self.assertEqual(apply.call_args_list[-1].args[1:3], (build.CLIP_CATALOG, build.CLIP_SHA))
        with self.assertRaisesRegex(ValueError, "combined"):
            build.pack(self.stage, self.home / "invalid.zip", clips=True)
        build.pack(self.stage, self.home / "dev16.zip", combined=True)
        baseline = json.loads((self.stage / build.FILES[-1]).read_bytes())
        self.assertNotIn("clip_catalog_sha256", baseline)
        self.assertNotIn("transitions_sha256", baseline)
        build.pack(self.stage, self.home / "dev17.zip", combined=True, clips=True)
        experimental = json.loads((self.stage / build.FILES[-1]).read_bytes())
        self.assertEqual(experimental, dict(baseline, spire="1.3.0-dev.17", clip_catalog_sha256=build.CLIP_SHA))

    def test_transition_patch_follows_catalog_and_is_pinned(self):
        data = build.TRANSITIONS.read_bytes().replace(b"\r\n", b"\n")
        self.assertEqual(hashlib.sha256(data).hexdigest(), build.TRANSITIONS_SHA)
        self.assertNotIn("probes", build.FEATURES[-1].split(","))
        with patch.object(build, "checkout"), patch.object(build, "apply_checked") as apply:
            build.checkout_combined(self.home, transitions=True)
            self.assertEqual([x.args[1:3] for x in apply.call_args_list[-3:]], [
                (build.STOCK_GEAR, build.STOCK_GEAR_SHA),
                (build.CLIP_CATALOG, build.CLIP_SHA),
                (build.TRANSITIONS, build.TRANSITIONS_SHA),
            ])
        with self.assertRaisesRegex(ValueError, "combined"):
            build.pack(self.stage, self.home / "invalid.zip", transitions=True)
        edited = self.home / "edited.patch"
        edited.write_bytes(data + b"\n")
        with patch.object(build.subprocess, "run") as git:
            with self.assertRaisesRegex(ValueError, "Unexpected"):
                build.apply_checked(self.home, edited, build.TRANSITIONS_SHA, "transitions")
            git.assert_not_called()

    def test_grip_trial_keeps_dev17_and_excludes_transitions(self):
        data = build.GRIP.read_bytes().replace(b"\r\n", b"\n")
        self.assertEqual(hashlib.sha256(data).hexdigest(), build.GRIP_SHA)
        with patch.object(build, "checkout") as checkout, patch.object(build, "apply_checked") as apply:
            with self.assertRaisesRegex(ValueError, "only one trial"):
                build.checkout_combined(self.home, transitions=True, grip=True)
            checkout.assert_not_called()
            build.checkout_combined(self.home, grip=True)
            self.assertEqual([x.args[1:3] for x in apply.call_args_list[-2:]], [
                (build.CLIP_CATALOG, build.CLIP_SHA), (build.GRIP, build.GRIP_SHA)])
        with self.assertRaisesRegex(ValueError, "combined"):
            build.pack(self.stage, self.home / "standalone.zip", grip=True)
        with self.assertRaisesRegex(ValueError, "only one trial"):
            build.pack(self.stage, self.home / "both.zip", combined=True, transitions=True, grip=True)

    def test_player_commands_match_checkout_manifest_and_checksum(self):
        def fake_compile(source, stage):
            for path in self.stage.iterdir():
                (stage / path.name).write_bytes(path.read_bytes())

        with (patch.object(build.sys, "platform", "win32"),
              patch.object(build, "checkout_combined") as checkout,
              patch.object(build, "compile_player", fake_compile),
              patch.object(build, "smoke"), redirect_stdout(io.StringIO())):
            for flags, version in [([], 16), (["--clip-catalog"], 17), (["--transitions"], 18), (["--grip"], 19)]:
                out = self.home / f"dev{version}.zip"
                with patch.object(build.sys, "argv", ["build.py", *flags, "--out", str(out)]):
                    build.main()
                self.assertEqual(checkout.call_args.kwargs, dict(clips=version == 17, transitions=version == 18, grip=version == 19))
                with zipfile.ZipFile(out) as archive:
                    doc = json.loads(archive.read("SPIRE-ENGINE.json"))
                if version == 16:
                    expected = doc.copy()
                if version == 17:
                    expected["clip_catalog_sha256"] = build.CLIP_SHA
                if version == 18:
                    expected["transitions_sha256"] = build.TRANSITIONS_SHA
                if version == 19:
                    expected.pop("transitions_sha256")
                    expected["grip_sha256"] = build.GRIP_SHA
                self.assertEqual(doc, dict(expected, spire=f"1.3.0-dev.{version}"))
                self.assertEqual(out.with_suffix(".zip.sha256").read_text(),
                                 f"{build.sha(out)}  {out.name}\n")
            with (patch.object(build.sys, "argv", ["build.py", "--out", "ambiguous.zip",
                                                   "--clip-catalog", "--transitions"]),
                  redirect_stderr(io.StringIO()), self.assertRaises(SystemExit)):
                build.main()
            self.assertEqual(checkout.call_count, 4)

    def test_modified_edges_rejected_before_application(self):
        path = self.home / "edited.patch"
        path.write_bytes(build.EDGES.read_bytes() + b"\n")
        with patch.object(build.subprocess, "run") as git:
            with self.assertRaisesRegex(ValueError, "Unexpected edges patch"):
                build.apply_checked(self.home, path, build.EDGES_SHA, "edges")
            git.assert_not_called()

    def test_modified_detail_rejected_before_application(self):
        path = self.home / "edited.patch"
        path.write_bytes(build.DETAIL.read_bytes() + b"\n")
        with patch.object(build, "DETAIL", path), patch.object(build.subprocess, "run") as git:
            with self.assertRaisesRegex(ValueError, "Unexpected detail patch"):
                build.apply_detail(self.home)
            git.assert_not_called()

    def test_modified_portraits_rejected_before_application(self):
        path = self.home / "edited.patch"
        path.write_bytes(build.PORTRAITS.read_bytes() + b"\n")
        with patch.object(build, "PORTRAITS", path), patch.object(build.subprocess, "run") as git:
            with self.assertRaisesRegex(ValueError, "Unexpected portrait patch"):
                build.apply_portraits(self.home)
            git.assert_not_called()

    def test_wrong_architecture_or_missing_licence(self):
        (self.stage / "LICENSE.txt").unlink()
        with self.assertRaisesRegex(ValueError, "LICENSE.txt"):
            build.pack(self.stage, self.home / "bad.zip")
        bad = self.exe.read_bytes().replace(b"\x64\x86", b"\x4c\x01")
        self.exe.write_bytes(bad)
        with self.assertRaisesRegex(ValueError, "64-bit"):
            build.check_exe(self.exe)

    def test_smoke_requires_both_mods_in_new_profile(self):
        calls = []

        def fake(args, cwd, env, **kwargs):
            self.assertEqual(cwd, self.stage)
            self.assertEqual(Path(env["KJK_HOME"]), self.home / "profile")
            calls.append(args[1])
            if args[1] == "--version":
                return f"kjk v{build.ENGINE} ({build.COMMIT}-dirty)"
            if args[2] == "add":
                self.assertTrue(args[3].is_file())
                self.assertTrue(args[3].is_relative_to(self.home / "profile" / "mods"))
                return '{"ok": true}'
            rows = [{"name": k, "enabled": True} for k in build.PACKS]
            rows[-1]["paused"] = "M201"
            return json.dumps({"ok": True, "game": "k1", "mods": rows})

        with patch.object(build.subprocess, "check_output", fake):
            with self.assertRaisesRegex(ValueError, "Both graphics"):
                build.smoke(self.stage, self.home)
        self.assertEqual(calls, ["--version", "mod", "mod", "mod"])

    def test_wrong_commit_never_gets_checked_out(self):
        with patch.object(build.subprocess, "run") as command:
            with patch.object(build.subprocess, "check_output", return_value="0" * 40):
                with self.assertRaisesRegex(ValueError, "revision"):
                    build.checkout(self.home / "src")
        self.assertEqual(command.call_count, 1)
        self.assertIn("--no-checkout", command.call_args.args[0])


if __name__ == "__main__":
    unittest.main()
