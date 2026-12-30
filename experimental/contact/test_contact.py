"""Offline guards for ankle geometry sampling."""
import hashlib
import unittest

from build_contact import PATCH, PATCH_SHA, rules


class ContactPatch(unittest.TestCase):
    def test_patch_scope(self):
        blob = PATCH.read_bytes().replace(b"\r\n", b"\n")
        self.assertEqual(hashlib.sha256(blob).hexdigest(), PATCH_SHA)
        lines = blob.decode().splitlines()
        self.assertEqual([s[6:] for s in lines if s.startswith("+++ b/")],
                         ["crates/game/src/foot_plant.rs"])
        self.assertFalse(any(s.startswith("-") and not s.startswith("--- a/") for s in lines))

    def test_opt_in_and_read_only(self):
        added = "\n".join(s[1:] for s in PATCH.read_text(encoding="utf-8").splitlines()
                          if s.startswith("+") and not s.startswith("+++"))
        self.assertIn('std::env::var("KJK_SPIRE_CONTACT").is_ok_and(|v| v == "1")', added)
        self.assertIn("contact: contact_probe().then(", added)
        self.assertIn("probe.before[side]", added)
        self.assertIn("probe.after[side]", added)
        self.assertNotIn(".write(", added)
        self.assertNotIn(".bend(", added)

    def test_private_version(self):
        build = rules()
        self.assertTrue(build.SPIRE.endswith("-contact." + PATCH_SHA[:12]))
        self.assertNotIn("checks", build.FEATURES[-1].split(","))


if __name__ == "__main__":
    unittest.main()
