import math
from array import array
from pathlib import Path
import tempfile
import unittest
import wave

import voice_clock as vc


class VoiceClock(unittest.TestCase):
    def test_native_camera_and_pause_commands(self):
        for fps in (24, 30, 60):
            for actor in vc.SHOTS:
                run, photo = [vc.commands(actor, fps, p) for p in (False, True)]
                self.assertNotIn("camera ", photo)
                self.assertNotIn("F2", run)
                self.assertEqual(photo.count("F2"), 2)
                self.assertIn(f"wait {fps}f; dump paused", photo)
                self.assertIn(f"roll line {fps}fps", photo)
                self.assertEqual(photo.count("dump v"), vc.counts(actor, fps)[0])
        with self.assertRaises(ValueError):
            vc.counts("carth", 0)

    def test_unique_runs(self):
        with self.assertRaisesRegex(ValueError, "separate captures"):
            vc.check("bastila", "classic", 24, Path("quiet"), Path("test"), Path("./test"))

    def test_roll(self):
        with tempfile.TemporaryDirectory() as tmp:
            d = Path(tmp)
            (d / "line.txt").write_text("640x360\n0\n41\n83\n125\n")
            with (d / "line.rgb").open("wb") as f:
                f.truncate(4 * 640 * 360 * 3)
            vc.check_roll(d, 2, 24, False)
            for args in [(2, 24, True), (2, 30, False), (1, 24, False)]:
                with self.assertRaises(ValueError):
                    vc.check_roll(d, *args)
            (d / "line.rgb").write_bytes(b"short")
            with self.assertRaises(ValueError):
                vc.check_roll(d, 2, 24, False)

    def test_stereo_capture_only(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "bus.wav"
            for channels in (1, 2):
                with wave.open(str(path), "wb") as wav:
                    wav.setparams((channels, 2, vc.RATE, 0, "NONE", ""))
                    wav.writeframes(bytes(48))
                if channels == 1:
                    with self.assertRaises(ValueError):
                        vc.read_audio(path)
                else:
                    self.assertEqual(len(vc.read_audio(path)), 24)
            path.write_bytes(path.read_bytes()[:-4])
            with self.assertRaises(ValueError):
                vc.read_audio(path)

    def test_measured_pause(self):
        def row(t, tick, photo=True):
            return {"sim": {"tick": tick, "hash": "same"}, "sound": {"captured_s": t},
                    "photo": {"on": photo, "speed": "Stopped" if photo else None},
                    "dialogue": {"speech_sample": {"at": tick/100}}}
        pcm = array("h", [0]) * (4 * vc.RATE)
        a, b, c = row(0.1, 1), row(0.1 + 26/24, 1), row(1.5, 2, False)
        self.assertAlmostEqual(vc.pause(a, b, c, pcm, 24), 1083.33, delta=0.03)
        for args in [(a, b, b), (a, row(0.7, 1), c), (a, row(b["sound"]["captured_s"], 2), c)]:
            with self.assertRaises(ValueError):
                vc.pause(*args, pcm, 24)
        pcm[vc.RATE] = 1
        with self.assertRaises(ValueError):
            vc.pause(a, b, c, pcm, 24)

    def test_delay_sign_and_anticipation(self):
        # Synthetic varying levels in 10 ms bins. No game audio or clip decoder.
        y = [round(1600 * (0.54 + 0.24*math.sin(0.17*i) + 0.21*math.cos(0.39*i))) for i in range(330)]
        pcm = array("h", (v for v in y for _ in range(2*vc.BIN)))
        times = [0.5 + i/30 for i in range(60)]
        start, smooth = vc.smooth(pcm, times)
        def value(t):
            t = t*100 + 1.3 - start
            i = math.floor(t)
            return smooth[i] + (smooth[i+1] - smooth[i])*(t-i)
        for lag in (-25, 0, 40):
            result = vc.offset(pcm, times, [value(t + lag/1000) for t in times])
            self.assertEqual(result["lag_ms"], lag)
            self.assertEqual(result["r"], 1)
        with self.assertRaises(ValueError):
            vc.offset(pcm, times, [0.25]*60)
        with self.assertRaises(ValueError):
            vc.offset(pcm[:vc.RATE], times, [value(t) for t in times])
        with self.assertRaises(ValueError):
            vc.offset(pcm, times[::-1], [value(t) for t in times])
        with self.assertRaises(ValueError):
            vc.offset(array("h", [0])*len(pcm), times, [value(t) for t in times])


if __name__ == "__main__":
    unittest.main()
