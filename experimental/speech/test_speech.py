"""Offline guards for the dialogue test build."""
import hashlib
import unittest

from build_speech import HERO, HERO_SHA, PATCH, PATCH_SHA, rules


class SpeechPatch(unittest.TestCase):
    def test_patch_scope(self):
        blob = PATCH.read_bytes().replace(b"\r\n", b"\n")
        self.assertEqual(hashlib.sha256(blob).hexdigest(), PATCH_SHA)
        files = [line[6:] for line in blob.decode().splitlines() if line.startswith("+++ b/")]
        self.assertEqual(files, ["crates/game/src/dialogue_view.rs", "crates/game/src/model_file.rs"])

    def test_hero_scope(self):
        blob = HERO.read_bytes().replace(b"\r\n", b"\n")
        self.assertEqual(hashlib.sha256(blob).hexdigest(), HERO_SHA)
        lines = blob.decode().splitlines()
        self.assertEqual([line[6:] for line in lines if line.startswith("+++ b/")],
                         ["crates/game/src/model_file.rs"])
        self.assertIn('+        let speech = name != "pfhc01"', lines)
        added = "\n".join(line[1:] for line in lines if line.startswith("+"))
        self.assertIn("asset.layer.rank == rank && asset.layer.name == source", added)
        self.assertIn('[ResType::MDL, ResType::MDX]', added)
        self.assertIn('.all(|kind| from(kind, vfs::resolver::Rank::Key, "chitin.key"))', added)
        self.assertIn('''|| (name == "pfhc01"
                && from(ResType::MDL, vfs::resolver::Rank::Rim, "rims/chargen.rim")
                && from(ResType::MDX, vfs::resolver::Rank::Rim, "rims/chargendx.rim"))''', added)
        self.assertEqual(added.count("Rank::Rim"), 2)
        self.assertFalse(any(line.startswith("-") and
                             ("owner" in line or "resolver.mod_file" in line or "resolver.game" in line)
                             for line in lines))

    def test_private_version(self):
        build = rules()
        self.assertTrue(build.SPIRE.endswith("-speech." + PATCH_SHA[:12] + ".lids." + HERO_SHA[:12]))
        self.assertNotIn("checks", build.FEATURES[-1].split(","))


if __name__ == "__main__":
    unittest.main()
