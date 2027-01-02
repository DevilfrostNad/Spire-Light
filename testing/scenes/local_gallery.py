#!/usr/bin/env python3
"""Локальная галерея снимков capture_modules.py. Нужны Python 3.11+ и Pillow."""
import argparse
import json
import os
from pathlib import Path
import re
from urllib.parse import quote

from PIL import Image, ImageStat

from capture_modules import DETAIL, SPIRE, SUPPORTED, unique_fields
import module_coverage as coverage

TEMPLATE = Path(__file__).with_name("local_gallery.html")
MODES = {"classic": ("advanced", "kjk.kotor.classic_rtwp"), "ja": ("ja", None)}


def directory(path):
    """Reject links and Windows junctions before entering a capture tree."""
    if ".." in path.parts:
        raise ValueError("Укажите прямой путь к папке.")
    path = path.absolute()
    if not all(coverage.plain(p, True) for p in (*reversed(path.parents), path)):
        raise ValueError("Нужны обычные папки без ссылок.")
    return path


def document(path):
    return coverage.obj(json.loads(coverage.read(path)))


def inspect_run(folder, areas, root, version=SPIRE):
    module, _, mode = folder.name.rpartition("-")
    if module not in areas or mode not in MODES or not coverage.plain(folder, True):
        return None
    run = coverage.obj(json.loads(coverage.read(folder / "run.json"), object_pairs_hook=unique_fields))
    if (version not in SUPPORTED or run.get("spire") != version
            or run.get("module") != module or run.get("mode") != mode
            or type(run.get("exit_code")) is not int or run["exit_code"] != 0):
        return None

    logs = folder / "home/logs"
    if not (coverage.plain(folder / "home", True) and coverage.plain(logs, True)):
        return None
    sessions = [p for p in logs.iterdir() if coverage.plain(p, True)]
    if len(sessions) != 1:
        return None
    session = sessions[0]
    image = session / "view.png"
    relative = image.relative_to(root)
    if any(":" in part or "\\" in part or part == ".." for part in relative.parts):
        return None
    if not coverage.png(image):
        return None
    with Image.open(image, formats=["PNG"]) as frame:
        if frame.size != (1280, 720) or frame.is_animated:
            return None
        frame.verify()
    with Image.open(image, formats=["PNG"]) as frame:
        frame.load()
        # Ignore the bright HUD along the edges. This only flags frames
        # for manual inspection, including legitimately dark locations.
        centre = ImageStat.Stat(frame.crop((200, 120, 1080, 600)).convert("L"))

    view = document(session / "view.json")
    facts = coverage.obj(view.get("facts"))
    sim = coverage.obj(facts.get("sim"))
    tick = sim.get("tick")
    if (sim.get("module") != module or sim.get("source", "live") != "live"
            or type(tick) is not int or not 0 <= tick < 2**53):
        return None
    notes = []
    if centre.stddev[0] < 3:
        notes.append("В центре кадра почти нет деталей. Проверьте камеру и загрузку.")
    elif centre.mean[0] < 12:
        notes.append("Очень тёмная сцена. Проверьте, видны ли проход и ориентиры.")
    manifest = session / "manifest.json"
    observed = coverage.version_of(run, view, facts, document(manifest) if manifest.exists() else {})
    if observed != version:
        notes.append("Версия движка не подтверждена")
    if run.get("detail") != DETAIL or not re.fullmatch("[a-f0-9]{64}", str(run.get("sha256"))):
        notes.append("Не подтверждены параметры запуска")
    duel, rtwp = (coverage.obj(facts.get(k)) for k in ("duel", "rtwp"))
    if "mode" not in rtwp or (duel.get("rules"), rtwp.get("mode")) != MODES[mode]:
        notes.append("Режим боя не подтверждён")
    if tick != 375 or sim.get("source") != "live" or not re.fullmatch("[a-f0-9]{64}", str(sim.get("hash"))):
        notes.append("Не подтверждено состояние на такте 375")
    if (view.get("error") or view.get("ok") is False or sim.get("script_faults") != []
            or sim.get("cap_hits") != 0 or coverage.obj(facts.get("ui")).get("refusals") != []
            or coverage.obj(facts.get("scene")).get("creature_refusals")):
        notes.append("Сбой или неполные данные симуляции")
    life, pipes = (coverage.obj(facts.get(k)) for k in ("lifecycle", "pipelines"))
    if life.get("loading_screen") is not False or life.get("installing"):
        notes.append("Загрузка сцены не подтверждена")
    if type(pipes.get("total")) is not int or pipes["total"] <= 0 or pipes.get("failed") != 0:
        notes.append("Ошибка или неполные данные шейдеров")
    if pipes.get("waiting") != 0:
        notes.append("Ожидание шейдеров" if pipes.get("waiting") else "Нет данных о готовности шейдеров")
    if coverage.obj(facts.get("fade")).get("alpha") != 0:
        notes.append("Возможно затемнение экрана")

    # Never derive a path or a caption from the console text.
    logfile = session / "kjk.log"
    log = coverage.read(logfile) if os.path.lexists(logfile) else ""
    pairs, dumps, shots = coverage.links(log)
    commands = [(m[1], m[2]) for line in log.splitlines() if (m := coverage.DONE.search(line))
                and m[1] in ("tick", "dump", "screenshot", "quit")]
    if (commands != [("tick", str(tick)), ("dump", "view"), ("screenshot", "view"), ("quit", None)]
            or pairs.get("view") != "view" or dumps["view"] != 1 or shots["view"] != 1
            or re.findall(r"module transition: module=(\w+)", log) != [module]):
        notes.append("Последовательность съёмки не подтверждена")
    if re.search(r"\bERROR\b|panicked at|device lost|runs on stand-ins", log, re.I):
        notes.append("Ошибка или подмена ресурсов в журнале")
    return dict(module=module, planet=areas[module], mode=mode, version=observed, tick=tick,
                image=quote(relative.as_posix(), safe="/"), status="review" if notes else "ready", notes=notes)


def build(modules, qa, out, version=SPIRE):
    if version not in SUPPORTED:
        raise ValueError("Выберите сборку dev.16 или dev.17.")
    root = directory(out.parent)
    if out.suffix.lower() != ".html" or ":" in out.name or os.path.lexists(out):
        raise ValueError("Выберите новое имя HTML-файла.")
    areas = coverage.inventory(directory(modules))
    template = coverage.read(TEMPLATE)
    if template.count("__DATA__") != 1:
        raise ValueError("В шаблоне требуется одна метка данных.")
    rows = []
    batches = set()
    for path in qa:
        if not path.absolute().is_relative_to(root):
            raise ValueError("Снимки должны находиться внутри папки галереи.")
        batches.add(directory(root / path.absolute().relative_to(root)))
    for batch in sorted(batches):
        for folder in sorted(batch.iterdir()):
            try:
                row = inspect_run(folder, areas, root, version)
            except (OSError, ValueError, RecursionError, SyntaxError, Image.DecompressionBombError):
                continue
            if row:
                rows.append(row)
    if not rows:
        raise ValueError("Подтверждённых снимков нет.")
    data = json.dumps(rows, ensure_ascii=False, separators=(",", ":")).replace("<", r"\u003c")
    with out.open("x", encoding="utf-8") as file:
        file.write(template.replace("__DATA__", data))
    return rows


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    parser.add_argument("--modules", required=True, type=Path)
    parser.add_argument("--qa", required=True, type=Path, nargs="+")
    parser.add_argument("--out", required=True, type=Path)
    parser.add_argument("--version", choices=SUPPORTED, default=SPIRE, help="Одна версия съёмки, по умолчанию dev.16")
    args = parser.parse_args(argv)
    try:
        rows = build(args.modules, args.qa, args.out, args.version)
    except (OSError, ValueError) as error:
        parser.error(str(error) if type(error) is ValueError else "Проверьте доступ к файлам галереи.")
    review = sum(row["status"] == "review" for row in rows)
    print(f"Кадров {len(rows)} · готовы {len(rows) - review} · проверить {review}")


if __name__ == "__main__":
    main()
