"""An offline synthetic fixture, no executable or game is run."""
import hashlib
import importlib.util
from pathlib import Path
import struct
import tempfile
import unittest

from build_qa import ROOT, TRACE, TRACE_SHA, rules
from run_chain import verify_binary


class CampaignBuild(unittest.TestCase):
    def test_trace_build(self):
        self.assertEqual(hashlib.sha256(TRACE.read_bytes().replace(b"\r\n", b"\n")).hexdigest(), TRACE_SHA)
        qa = rules(trace=True)
        self.assertEqual(qa.SPIRE, rules().SPIRE + ".trace." + TRACE_SHA[:12])
        self.assertEqual(qa.FEATURES, rules().FEATURES)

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
