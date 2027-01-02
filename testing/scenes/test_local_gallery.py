"""Synthetic capture batches only. No engine, game files or network required."""
from contextlib import redirect_stdout
from io import StringIO
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch
from urllib.parse import unquote, urlsplit

from PIL import Image

import local_gallery as gallery


class Gallery(unittest.TestCase):
    def setUp(self):
        self.root = Path(self.enterContext(tempfile.TemporaryDirectory())) / "PrivatePlayer"
        self.modules = self.root / "modules"
        self.modules.mkdir(parents=True)
        (self.modules / "tar_m02ac.mod").touch()
        (self.modules / "stunt_01.rim").touch()
        self.home = self.root / "gallery"
        self.out = self.home / "worlds.html"
        self.batch = self.home / "Scenes" / "тест #1%"
        self.session = self.capture(self.batch)

    def capture(self, batch, mode="classic", module="tar_m02ac", version=gallery.SPIRE):
        folder = batch / f"{module}-{mode}"
        session = folder / "home/logs/20270101-120000-1234"
        session.mkdir(parents=True)
        run = dict(module=module, mode=mode, spire=version, sha256="a"*64, detail=gallery.DETAIL, exit_code=0)
        (folder / "run.json").write_text(json.dumps(run), encoding="utf-8")
        facts = dict(sim=dict(module=module, tick=375, hash="b"*64, source="live", script_faults=[], cap_hits=0),
                     duel=dict(rules="advanced" if mode == "classic" else "ja"),
                     rtwp=dict(mode="kjk.kotor.classic_rtwp" if mode == "classic" else None),
                     ui=dict(refusals=[]), scene=dict(creature_refusals=[]),
                     lifecycle=dict(loading_screen=False), pipelines=dict(total=90, failed=0, waiting=0),
                     fade=dict(alpha=0.0))
        (session / "view.json").write_text(json.dumps(dict(facts=facts)), encoding="utf-8")
        log = (f"INFO vram: module transition: module={module} generation=0\n"
               "INFO console: done: tick 375 (239 frames, 2988 ms)\n"
               "INFO console: done: dump view (0 frames, 4 ms)\n"
               "INFO console: done: screenshot view (4 frames, 51 ms)\n"
               "INFO console: done: quit\nINFO sim: wrote C:\\PrivatePlayer\\anything\n")
        (session / "kjk.log").write_text(log, encoding="utf-8")
        frame = Image.new("RGB", (1280, 720))
        frame.paste((72, 72, 72), (0, 0, 640, 720))
        frame.save(session / "view.png")
        return session

    def test_cli_with_two_batches_and_real_template(self):
        other = self.home / "Scenes" / "batch2"
        ja = self.capture(other, "ja")
        with redirect_stdout(StringIO()):
            gallery.main(["--modules", str(self.modules), "--qa", str(other), str(self.batch), str(other),
                          "--out", str(self.out)])
        text = self.out.read_text(encoding="utf-8")
        self.assertNotIn("PrivatePlayer", text)
        self.assertNotIn("__DATA__", text)
        rows, _ = json.JSONDecoder().raw_decode(text.split("const data=", 1)[1])
        self.assertEqual(sorted(row["mode"] for row in rows), ["classic", "ja"])
        for row in rows:
            uri = urlsplit(row["image"])
            self.assertFalse(uri.scheme or uri.netloc or uri.query or uri.fragment)
            self.assertFalse(set("\\# ") & set(uri.path))
            picture = self.home / unquote(uri.path)
            self.assertEqual(picture, (ja if row["mode"] == "ja" else self.session) / "view.png")
            self.assertEqual(row, dict(module="tar_m02ac", planet="Тарис", version=gallery.SPIRE,
                                       mode=row["mode"], image=row["image"], tick=375, notes=[], status="ready"))

    def test_one_version_per_gallery_even_without_dump_version(self):
        clips = "1.3.0-dev.17"
        future = self.home / "Scenes" / "future"
        self.capture(self.batch, "ja", version=clips)
        self.capture(future, version="1.3.0-dev.18")
        batches = [self.batch, future]
        old, = gallery.build(self.modules, batches, self.home / "old.html")
        self.assertEqual((old["version"], old["mode"], old["status"]), ("1.3.0-dev.16", "classic", "ready"))
        with redirect_stdout(StringIO()):
            gallery.main(["--modules", str(self.modules), "--qa", *map(str, batches),
                          "--version", clips, "--out", str(self.out)])
        text = self.out.read_text(encoding="utf-8")
        rows, _ = json.JSONDecoder().raw_decode(text.split("const data=", 1)[1])
        new, = rows
        self.assertEqual((new["version"], new["mode"], new["status"]), (clips, "ja", "ready"))
        with self.assertRaises(ValueError):
            gallery.build(self.modules, batches, self.home / "unsupported.html", "1.3.0-dev.18")

    def test_conflicting_or_ambiguous_clip_version(self):
        clips = "1.3.0-dev.17"
        session = self.capture(self.batch, "ja", version=clips)
        (session / "manifest.json").write_text(json.dumps({"spire_version": gallery.SPIRE}))
        row, = gallery.build(self.modules, [self.batch], self.out, clips)
        self.assertEqual((row["version"], row["status"]), ("unknown", "review"))
        self.assertIn("Версия движка не подтверждена", row["notes"])
        run = session.parents[2] / "run.json"
        run.write_text('{"spire":"1.3.0-dev.16",' + run.read_text()[1:])
        with self.assertRaises(ValueError):
            gallery.build(self.modules, [self.batch], self.home / "duplicate.html", clips)

    def test_hud_cannot_mask_an_empty_or_dark_view(self):
        for level, note in [(0, "почти нет деталей"), (16, "Очень тёмная сцена"), (255, "почти нет деталей")]:
            with self.subTest(level=level):
                frame = Image.new("RGB", (1280, 720), "white")
                frame.paste((level,)*3, (200, 120, 1080, 600))
                if level == 16:
                    frame.paste((0, 0, 0), (200, 120, 640, 600))
                frame.save(self.session / "view.png")
                row = gallery.inspect_run(self.session.parents[2], {"tar_m02ac": "Тарис"}, self.home)
                self.assertEqual(row["status"], "review")
                self.assertIn(note, row["notes"][0])

    def test_review_only_uses_static_notes(self):
        path = self.session / "view.json"
        view = json.loads(path.read_text())
        sensitive = "</script><script>PrivatePlayer()</script>"
        view["facts"]["pipelines"]["waiting"] = 2
        view["facts"]["fade"]["alpha"] = 0.75
        view["facts"]["sim"]["script_faults"] = [sensitive]
        view["facts"]["duel"]["rules"] = "ja"
        view["facts"]["sim"]["tick"] = 376
        view["spire"] = "1.3.0-dev.15"
        path.write_text(json.dumps(view))
        with (self.session / "kjk.log").open("a") as log:
            log.write("ERROR " + sensitive)
        row, = gallery.build(self.modules, [self.batch], self.out)
        self.assertEqual((row["status"], row["tick"]), ("review", 376))
        notes = " ".join(row["notes"]).lower()
        for reason in ("шейдер", "затемнение", "симуляци", "режим", "такт", "верси", "съёмк", "журнал"):
            self.assertIn(reason, notes)
        self.assertNotIn("PrivatePlayer", self.out.read_text(encoding="utf-8"))

    def test_incomplete_or_duplicate_console_events_require_review(self):
        logfile = self.session / "kjk.log"
        log = logfile.read_text()
        logfile.unlink()
        for i, events in enumerate((None, log.replace("dump view", "dump other"),
                                    log + "INFO console: done: screenshot view\n")):
            if events:
                logfile.write_text(events)
            row, = gallery.build(self.modules, [self.batch], self.home / f"part{i}.html")
            self.assertEqual(row["status"], "review")
            self.assertIn("съёмки", row["notes"][0])

    def test_unfinished_foreign_broken_or_ambiguous_frames(self):
        self.capture(self.batch, module="stunt_01")
        self.capture(self.batch, module="end_m01aa")
        run = self.session.parents[2] / "run.json"
        meta = json.loads(run.read_text())
        for bad in (dict(exit_code=-1), dict(exit_code=False), dict(mode="ja"), dict(module="../other")):
            run.write_text(json.dumps(meta | bad))
            with self.assertRaises(ValueError):
                gallery.build(self.modules, [self.batch], self.out)
        run.write_text(json.dumps(meta))
        other = self.session.parent / "other"
        other.mkdir()
        with self.assertRaises(ValueError):
            gallery.build(self.modules, [self.batch], self.out)
        other.rmdir()
        (self.session / "view.png").write_bytes(b"not an image")
        with self.assertRaises(ValueError):
            gallery.build(self.modules, [self.batch], self.out)
        self.assertFalse(self.out.exists())

    def test_no_escape_overwrite_or_duplicate_injection(self):
        for unsafe in (self.root, self.batch / ".." / self.batch.name):
            with self.assertRaises(ValueError):
                gallery.build(self.modules, [unsafe], self.out)
        bad = self.home / "template.html"
        with patch.object(gallery, "TEMPLATE", bad):
            for content in ("", "__DATA__ __DATA__"):
                bad.write_text(content)
                with self.assertRaises(ValueError):
                    gallery.build(self.modules, [self.batch], self.out)
        self.out.write_text("keep")
        with self.assertRaises(ValueError):
            gallery.build(self.modules, [self.batch], self.out)
        self.assertEqual(self.out.read_text(), "keep")

    def test_links_do_not_escape(self):
        link = self.home / "alias"
        try:
            link.symlink_to(self.batch.parent, target_is_directory=True)
        except OSError:
            self.skipTest("Создание ссылок недоступно")
        with self.assertRaises(ValueError):
            gallery.build(self.modules, [link / self.batch.name], self.out)
        image = self.session / "view.png"
        external = self.root / "picture.png"
        image.rename(external)
        image.symlink_to(external)
        with self.assertRaises(ValueError):
            gallery.build(self.modules, [self.batch], self.out)
        self.assertFalse(self.out.exists())


if __name__ == "__main__":
    unittest.main()
