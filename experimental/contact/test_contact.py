"""Offline guards for ankle geometry sampling."""
import hashlib
import unittest

from build_contact import DROID, DROID_SHA, PATCH, PATCH_SHA, SUPPORT, SUPPORT_SHA, rules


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

    def test_protocol_droid_probe_is_read_only(self):
        blob = DROID.read_bytes().replace(b"\r\n", b"\n")
        self.assertEqual(hashlib.sha256(blob).hexdigest(), DROID_SHA)
        lines = blob.decode().splitlines()
        self.assertEqual([s[6:] for s in lines if s.startswith("+++ b/")],
                         ["crates/game/src/play_view.rs", "crates/game/src/viewer/spire_models.rs"])
        self.assertFalse(any(s.startswith("-") and not s.startswith("--- a/") for s in lines))
        added = "\n".join(s[1:] for s in lines if s.startswith("+") and not s.startswith("+++"))
        self.assertIn('dump_due.0 && std::env::var("KJK_SPIRE_DROID_CONTACT")', added)
        self.assertIn('eq_ignore_ascii_case("c_drdprot")', added)
        self.assertIn('eq_ignore_ascii_case("l_drdprot")', added)
        self.assertIn('"vertices": ir.meshes.iter()', added)
        self.assertIn('foot("rfoot02")', added)
        self.assertIn('foot("lfoot02")', added)
        # In this private build only the additional droid name may change
        # model selection. Keep the existing refinement rules and cap.
        scope = lines[lines.index("+++ b/crates/game/src/viewer/spire_models.rs")+1:]
        self.assertEqual([s[1:].strip() for s in scope if s.startswith("+")], ['| "l_drdprot"'])
        self.assertIn('mesh.node == ix && !mesh.skinned', added)
        self.assertIn('first_person::place(', added)
        self.assertIn('foot("lfoot")', added)
        self.assertIn('foot("rfoot")', added)
        self.assertNotIn("&mut transforms", added)
        self.assertNotIn("foot_plant::", added)

    def test_drawn_floor_and_isolated_support(self):
        blob = SUPPORT.read_bytes().replace(b"\r\n", b"\n")
        self.assertEqual(hashlib.sha256(blob).hexdigest(), SUPPORT_SHA)
        lines = blob.decode().splitlines()
        self.assertEqual([s[6:] for s in lines if s.startswith("+++ b/")],
                         ["crates/game/src/cast.rs", "crates/game/src/play_view.rs"])
        self.assertFalse(any(s.startswith("-") and not s.startswith("--- a/") for s in lines))
        added = "\n".join(s[1:] for s in lines if s.startswith("+") and not s.startswith("+++"))
        for token in ('"drawn_m"', '"lift_m"', 'KJK_SPIRE_DROID_LIFT_MM', '_ => 0.0',
                      'eq_ignore_ascii_case("tar_m02ac")', 'eq_ignore_ascii_case("l_drdprot")',
                      '1257 | 1354', 'Some(id) != stage.me', 'at.state.ground.is_some()',
                      '!self.staged', 'grounding.is_none()', 'visible.normal.z >= 0.999'):
            self.assertIn(token, added)
        self.assertEqual(rules(support=True).SPIRE, rules().SPIRE + ".support." + SUPPORT_SHA[:12])

    def test_private_version(self):
        build = rules()
        self.assertTrue(build.SPIRE.endswith("-contact." + PATCH_SHA[:12] + ".droid." + DROID_SHA[:12]))
        self.assertNotIn("checks", build.FEATURES[-1].split(","))


if __name__ == "__main__":
    unittest.main()
