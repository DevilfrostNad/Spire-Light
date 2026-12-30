"""Offline guards for the lens test build."""
import hashlib
import unittest

from build_photo import PATCH, PATCH_SHA, rules


class LensPatch(unittest.TestCase):
    def test_patch_scope(self):
        blob = PATCH.read_bytes().replace(b"\r\n", b"\n")
        self.assertEqual(hashlib.sha256(blob).hexdigest(), PATCH_SHA)
        files = [line[6:] for line in blob.decode().splitlines() if line.startswith("+++ b/")]
        self.assertEqual(files, ["crates/game/src/" + name + ".rs"
                                 for name in ("photo_mode", "rolloff", "settings")])

    def test_private_version(self):
        build = rules()
        self.assertTrue(build.SPIRE.endswith("-photo." + PATCH_SHA[:12]))
        self.assertNotIn("checks", build.FEATURES[-1].split(","))


if __name__ == "__main__":
    unittest.main()
