"""Check the exact recipe and separation from combined installations."""
import hashlib
import unittest

from build_blend import PATCH, PATCH_SHA, rules


class BlendRecipe(unittest.TestCase):
    def test_patch_scope(self):
        blob = PATCH.read_bytes().replace(b"\r\n", b"\n")
        self.assertEqual(hashlib.sha256(blob).hexdigest(), PATCH_SHA)
        lines = blob.decode().splitlines()
        self.assertEqual([s[6:] for s in lines if s.startswith("+++ b/")],
                         ["crates/game_render/src/legacy_blend.rs"])
        added = "\n".join(s[1:] for s in lines if s.startswith("+") and not s.startswith("+++"))
        self.assertIn('std::env::var("KJK_SPIRE_BLEND_TEST")', added)
        self.assertIn('_ => BlendTrial::Native', added)
        self.assertIn('!is_modulate', added)
        self.assertIn('trans_blend.color.dst_factor == BlendFactor::One', added)
        self.assertNotIn('KJK_LEGACY_BLEND_MERGE', added)
        for option in ("clear", "swap", "whole", "mask", "direct"):
            self.assertIn(f'Ok("{option}") => BlendTrial::{option.title()}', added)

    def test_build_marker(self):
        build = rules()
        self.assertTrue(build.SPIRE.endswith("-blend." + PATCH_SHA[:12]))
        self.assertNotIn("checks", build.FEATURES[-1].split(","))
        self.assertNotIn(build.SPIRE, (build.COMBINED, build.PREVIOUS_COMBINED))
        self.assertEqual(rules().SPIRE, build.SPIRE)


if __name__ == "__main__":
    unittest.main()
