import unittest

import reflection_probe as probe


class ReflectionTest(unittest.TestCase):
    def test_six_snapshots(self):
        for scene in probe.SCENES:
            script = probe.commands(scene)
            self.assertEqual(script.count("camera "), 3)
            self.assertEqual(script.count("screenshot "), 6)
            self.assertIn("tick 375; anim 3;", script)
            self.assertTrue(script.endswith("quit"))
            for i in range(3):
                for key in ("a", "b"):
                    self.assertIn(f"dump {key}{i}; screenshot {key}{i};", script)

    def test_projection_only_in_diagnostic_variants(self):
        source = ("    if hit.kind == RAY_QUERY_INTERSECTION_NONE {\n"
                  "    let atten_base = select(0.35, 0.55, is_water_ssr);\n")
        mask, inside = probe.marked(source), probe.inside(source)
        for data in (mask, inside):
            self.assertEqual(data.count(b"abs(spire_clip.xy)"), 1)
            self.assertIn(b"spire_clip.w <= 0.0", data)
        self.assertIn(b"weight > 0.00001", mask)
        self.assertNotIn(b"frame_debug", inside)
        self.assertIn(b"return RtReflection(false", inside)
        with self.assertRaises(ValueError):
            probe.checked(source.encode(), probe.SSR)


if __name__ == "__main__":
    unittest.main()
