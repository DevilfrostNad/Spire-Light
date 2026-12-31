"""Offline guards for the lens test build."""
import hashlib
import unittest

from build_photo import KEYS, KEYS_SHA, PATCH, PATCH_SHA, rules


class LensPatch(unittest.TestCase):
    def test_patch_scope(self):
        blob = PATCH.read_bytes().replace(b"\r\n", b"\n")
        self.assertEqual(hashlib.sha256(blob).hexdigest(), PATCH_SHA)
        files = [line[6:] for line in blob.decode().splitlines() if line.startswith("+++ b/")]
        self.assertEqual(files, ["crates/game/src/" + name + ".rs"
                                 for name in ("photo_mode", "rolloff", "settings")]
                         + ["crates/game_render/src/spawn.rs"])

    def test_gaussian_library(self):
        # The standalone DepthOfFieldPlugin leaves dof.wesl without the
        # Gaussian library. The parent registers it and owns bloom and MSAA.
        diff = PATCH.read_text(encoding="utf-8").splitlines()
        self.assertEqual(diff.count("+        app.add_plugins(bevy_post_process::PostProcessPlugin);"), 1)
        self.assertIn("-        app.add_plugins(bevy_post_process::msaa_writeback::MsaaWritebackPlugin);", diff)
        self.assertIn("-                BloomPlugin,", diff)
        self.assertFalse(any(s.startswith("+") and "DepthOfFieldPlugin" in s for s in diff))

    def test_control_scope(self):
        blob = KEYS.read_bytes().replace(b"\r\n", b"\n")
        self.assertEqual(hashlib.sha256(blob).hexdigest(), KEYS_SHA)
        files = [line[6:] for line in blob.decode().splitlines() if line.startswith("+++ b/")]
        self.assertEqual(files, ["crates/game/src/photo_mode.rs"])

    def test_private_version(self):
        build = rules()
        self.assertTrue(build.SPIRE.endswith("-photo." + PATCH_SHA[:12] + ".keys." + KEYS_SHA[:12]))
        self.assertNotIn("checks", build.FEATURES[-1].split(","))


if __name__ == "__main__":
    unittest.main()
