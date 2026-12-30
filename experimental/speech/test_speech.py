"""Offline guards for the dialogue test build."""
import hashlib
import unittest

from build_speech import PATCH, PATCH_SHA, rules


class SpeechPatch(unittest.TestCase):
    def test_patch_scope(self):
        blob = PATCH.read_bytes().replace(b"\r\n", b"\n")
        self.assertEqual(hashlib.sha256(blob).hexdigest(), PATCH_SHA)
        files = [line[6:] for line in blob.decode().splitlines() if line.startswith("+++ b/")]
        self.assertEqual(files, ["crates/game/src/dialogue_view.rs", "crates/game/src/model_file.rs"])

    def test_private_version(self):
        build = rules()
        self.assertTrue(build.SPIRE.endswith("-speech." + PATCH_SHA[:12]))
        self.assertNotIn("checks", build.FEATURES[-1].split(","))


if __name__ == "__main__":
    unittest.main()
