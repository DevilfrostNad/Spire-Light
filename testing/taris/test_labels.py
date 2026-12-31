"""Synthetic label layouts without game files, screenshots or Pillow."""
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import check_labels as labels
from test_equipment import sample


class TestLabels(unittest.TestCase):
    def test_panel_size_and_widescreen_padding(self):
        self.assertEqual(list(labels.boxes((1024, 768))),
                         [(674, 413, 757, 477), (674, 491, 757, 555), (833, 260, 907, 292)])
        self.assertEqual(list(labels.boxes((1280, 800))),
                         [(851, 430, 937, 497), (851, 511, 937, 578), (1016, 271, 1094, 304)])
        self.assertEqual(list(labels.boxes((1680, 720))),
                         [(l + 200, t, r + 200, b) for l, t, r, b in labels.BOXES])
        self.assertEqual(tuple(labels.boxes((1280, 720))), labels.BOXES)
        with self.assertRaises(ValueError):
            list(labels.boxes((800, 600)))

    def test_runs_and_colors(self):
        blue, gray = (2, 114, 199), (120, 120, 120)
        rows = [blue, gray, blue, blue, gray] * 2 + [gray] * 5 + [gray, blue, gray, gray, gray]
        self.assertEqual(labels.lines(rows, 5), [(4, 2, 2), (1, 1, 1)])
        self.assertEqual(labels.lines([gray] * 8, 4), [])

    def test_fitted_and_clipped(self):
        defense = [(32, 9, 3)]
        self.assertFalse(labels.assess([(80, 11, 5)], [(85, 11, 5)], defense))
        self.assertFalse(labels.assess([(40, 8, 4), (3, 8, 1)], [(40, 8, 4), (8, 8, 1)], defense))
        self.assertEqual(labels.assess([(46, 15, 2)], [(46, 15, 2)], [(35, 15, 2)]),
                         ["DEF", "numbers"])
        self.assertEqual(labels.assess([(43, 9, 4), (27, 9, 2)], [(43, 9, 4), (33, 9, 2)], defense),
                         ["split"])
        self.assertEqual(labels.assess([], [], []), ["DEF", "layout"])

    def test_only_the_expected_scene(self):
        with tempfile.TemporaryDirectory() as tmp, patch.object(labels, "measure") as measure:
            run = Path(tmp)
            measure.return_value = [[(80, 11, 5)], [(85, 11, 5)], [(32, 9, 3)]]
            meta = dict(headless=True, script=labels.SCRIPT, render_adapter="fixture")
            (run / "manifest.json").write_text(json.dumps(meta))
            for name in ("ready", "opened", "end"):
                facts = sample(0, "BTN_INV_BODY" if name == "opened" else None)
                facts["ui"]["window"] = [960, 540]
                (run / (name + ".json")).write_text(json.dumps(dict(facts=facts)))
            self.assertFalse(labels.check(run, "classic")["issues"])
            measure.assert_called_once_with(run / "opened.png", (960, 540))
            with self.assertRaises(ValueError):
                labels.check(run, "ja")
            facts["ui"]["window"] = [1280, 720]
            (run / "end.json").write_text(json.dumps(dict(facts=facts)))
            with self.assertRaises(ValueError):
                labels.check(run, "classic")
            (run / "manifest.json").write_text(json.dumps(dict(meta, script="quit")))
            with self.assertRaises(ValueError):
                labels.check(run, "classic")


if __name__ == "__main__":
    unittest.main()
