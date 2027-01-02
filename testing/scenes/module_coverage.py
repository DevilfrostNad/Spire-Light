#!/usr/bin/env python3
"""Локальная карта проверок K1. Пример: module_coverage.py --modules K1/modules --qa Scenes."""
import argparse
from collections import Counter, defaultdict
import json
import os
from pathlib import Path
import re
import stat
import struct
import zlib

PLANETS = {"end_": "Эндар Спайр", "tar_": "Тарис", "ebo_": "Эбеновый ястреб", "dan": "Дантуин",
           "tat_": "Татуин", "kas_": "Кашиик", "man": "Манаан", "korr_": "Коррибан",
           "lev_": "Левиафан", "liv_": "Станция Явин", "unk_": "Неизвестная планета", "sta_": "Звёздная кузница"}
AREA = re.compile(r"(" + "|".join(PLANETS) + r")m[0-9]{2}[a-z]{2}|danm(?:13|15|16)|m12ab")
MODES = {"classic": "Classic", "ja": "JA", "advanced": "Advanced", "unknown": "Неизвестный режим"}
VERSION = re.compile(r"[0-9]+\.[0-9]+\.[0-9]+(?:-(?:dev|preview)\.[0-9]+)?")
DONE = re.compile(r"\bconsole: done: (\w+)(?:\s+([\w.-]+))?")
NOTE = "Учтены локальные кадры и загрузки. Качество изображения и прохождение требуют отдельной проверки."


def plain(path, directory=False):
    info = path.lstat()
    return (stat.S_ISDIR if directory else stat.S_ISREG)(info.st_mode) and not (
        getattr(info, "st_file_attributes", 0) & stat.FILE_ATTRIBUTE_REPARSE_POINT)


def inventory(folder):
    # Include playable races, the Ebon Hawk turret and Yavin. Exclude stunt
    # cutscenes, script companions, templates, K2 and unrelated custom names.
    areas = {}
    for path in folder.iterdir():
        name = path.stem.lower()
        match = AREA.fullmatch(name)
        if match and path.suffix.lower() in (".rim", ".mod") and plain(path):
            areas[name] = PLANETS[match[1] or ("ebo_" if name == "m12ab" else "dan")]
    if not areas:
        raise ValueError("В выбранной папке нет модулей KOTOR I.")
    return areas


def read(path):
    if not plain(path) or path.stat().st_size > 16 << 20:
        raise ValueError("Недоступный файл данных.")
    return path.read_text(encoding="utf-8-sig")


def obj(value):
    return value if isinstance(value, dict) else {}


def png(path):
    # Inspect the container without decoding, exporting or retaining pixels.
    if not plain(path):
        return False
    with path.open("rb") as f:
        header = f.read(33)
        if not header.startswith(b"\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR") or len(header) != 33:
            return False
        if 0 in struct.unpack(">II", header[16:24]) or zlib.crc32(header[12:29]) != int.from_bytes(header[29:], "big"):
            return False
        data = False
        for _ in range(4096):
            chunk = f.read(8)
            if len(chunk) != 8:
                return False
            length, kind = struct.unpack(">I4s", chunk)
            if kind == b"IEND":
                return data and not length and f.read(5) == b"\xaeB\x60\x82"
            data |= kind == b"IDAT" and length > 0
            f.seek(length + 4, 1)
    return False


def links(log):
    """Only completed, consecutive dump/screenshot commands in this run."""
    pairs, dumps, shots = {}, Counter(), Counter()
    pending = None
    for line in log.splitlines():
        if "module transition:" in line:
            pending = None
        match = DONE.search(line)
        if not match:
            continue
        command, label = match.groups()
        if command == "screenshot" and label:
            shots[label] += 1
            if pending:
                pairs[pending] = label
        pending = label if command == "dump" else None
        if pending:
            dumps[pending] += 1
    return pairs, dumps, shots


def mode_of(facts, run, settings):
    # Classic also reports duel.rules=advanced. This field only identifies JA.
    names = {str(v).lower() for v in (obj(facts.get("rtwp")).get("mode"), run.get("mode"),
                                      settings.get("game.combat_mode"))}
    if "kjk.kotor.classic_rtwp" in names:
        names.add("classic")
    if obj(facts.get("duel")).get("rules") == "ja":
        names.add("ja")
    known = names & {"classic", "ja", "advanced"}
    return next(iter(known)) if len(known) == 1 else "unknown"


def version_of(*records):
    # The upstream git revision often has a dirty suffix shared by multiple
    # Spire builds. It cannot prove a particular dev release.
    versions = {v for record in records for key in ("spire", "spire_version")
                if isinstance(v := record.get(key), str) and VERSION.fullmatch(v)}
    return next(iter(versions)) if len(versions) == 1 else "unknown"


def observations(folder, files, metadata, areas, issues):
    def document(path):
        return obj(json.loads(read(path))) if path.is_file() else {}

    log = read(folder / "kjk.log") if "kjk.log" in files else ""
    if re.search(r"\bERROR\b|panicked at|device lost", log, re.I):
        issues["ошибка в журнале"] += 1
        return
    run, settings = document(metadata / "run.json"), document(metadata / "settings.json")
    manifest = document(folder / "manifest.json")
    pairs, dumps, shots = links(log)
    docs = {metadata / "run.json": run, metadata / "settings.json": settings, folder / "manifest.json": manifest}
    for filename in files:
        path = folder / filename
        if path.suffix.lower() != ".json":
            continue
        try:
            doc = docs[path] if path in docs else document(path)
            facts = obj(doc.get("facts"))
            sim = obj(facts.get("sim"))
            module = str(sim.get("module", "")).lower()
            if module not in areas:
                if module:
                    issues["модуль вне списка"] += 1
                continue
            life = obj(facts.get("lifecycle"))
            if (sim.get("source", "live") != "live" or sim.get("script_faults") or sim.get("cap_hits")
                    or life.get("loading_screen") or life.get("installing") or obj(facts.get("pipelines")).get("failed")
                    or doc.get("error") or doc.get("ok") is False or run.get("exit_code", 0) != 0):
                issues["ошибка или незавершённая загрузка"] += 1
                continue
            mode = mode_of(facts, run, settings)
            if mode == "unknown":
                issues["режим не определён или противоречив"] += 1
            version = version_of(doc, facts, run, manifest)
            stem = path.stem
            target = pairs.get(stem, stem)
            ambiguous = (dumps[stem] > 1 or shots[target] > 1 or
                         (stem not in pairs and target in pairs.values()))
            if ambiguous:
                issues["неоднозначная связь кадров"] += 1
            image = folder / (target + ".png")
            frame = not ambiguous and image.name in files and png(image)
            if not frame and not ambiguous and (image.name in files or stem in pairs):
                issues["PNG отсутствует или повреждён"] += 1
            yield module, mode, version, frame
        except (OSError, ValueError, RecursionError):
            issues["ошибка чтения факта"] += 1


def collect(modules, qa, version=None):
    if not plain(modules, True) or not qa or not all(plain(root, True) for root in qa):
        raise ValueError("Выберите обычные папки модулей и проверок.")
    areas, issues, seen = inventory(modules), Counter(), set()
    evidence = defaultdict(dict)
    versions = Counter()
    for root in qa:
        root = root.absolute()
        for name, dirs, files in os.walk(root, onerror=lambda _: issues.update(["ошибка обхода"])):
            folder = Path(name)
            if name in seen:
                dirs.clear()
                continue
            seen.add(name)
            try:
                dirs[:] = [d for d in dirs if plain(folder / d, True)]
                if not any(f.lower().endswith(".json") for f in files):
                    continue
                # Never read metadata above the explicitly selected QA root.
                base = folder
                if folder.parent.name == "logs" and folder.parent.parent.name == "home":
                    candidate = folder.parents[2]
                    if candidate.is_relative_to(root):
                        base = candidate
                for module, mode, build, frame in observations(folder, set(files), base, areas, issues):
                    versions[build] += 1
                    if version and build != version:
                        continue
                    row = evidence[module]
                    if frame or mode not in row:
                        row[mode] = "frame" if frame else "load"
            except (OSError, ValueError, RecursionError):
                issues["ошибка чтения запуска"] += 1
    planets = {name: {m: evidence.get(m, {}) for m in sorted(areas) if areas[m] == name}
               for name in PLANETS.values() if name in areas.values()}
    return dict(note=NOTE, total=len(areas), versions=dict(versions), selected=version,
                frames=sum("frame" in row.values() for row in evidence.values()),
                load_only=sorted(m for m, row in evidence.items() if "frame" not in row.values()),
                missing=sorted(areas.keys() - evidence.keys()), planets=planets, issues=dict(issues))


def summary(report):
    print(NOTE)
    print("Кадры — {frames}/{total}.".format(**report), "Только загрузка —", len(report["load_only"]),
          "Без фактов —", len(report["missing"]))
    if report["selected"]:
        print("Выбрана версия Spire", report["selected"])
    for version, count in sorted(report["versions"].items()):
        print("Spire", version if version != "unknown" else "без подтверждённой версии", "· найдено фактов", count)
    for planet, rows in report["planets"].items():
        print(planet, "· модулей", len(rows))
        for mode, title in MODES.items():
            groups = [" ".join(m for m, states in rows.items() if states.get(mode) == state)
                      for state in ("frame", "load")]
            if any(groups):
                print(" ", title, "· кадр", groups[0] or "—", "· только загрузка", groups[1] or "—")
        print("  Без фактов", " ".join(m for m, states in rows.items() if not states) or "—")
    for issue, count in sorted(report["issues"].items()):
        print(issue, count)


def main():
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("--modules", type=Path, required=True, help="Папка modules первой KOTOR")
    cli.add_argument("--qa", type=Path, nargs="+", required=True, help="Папки с локальными фактами и снимками KJK")
    cli.add_argument("--version", help="Учитывать только явно указанную в фактах версию Spire, например 1.3.0-dev.16")
    cli.add_argument("--json", action="store_true", help="Вывести сводку в JSON")
    args = cli.parse_args()
    if args.version and not VERSION.fullmatch(args.version):
        cli.error("Неверная версия Spire.")
    try:
        result = collect(args.modules, args.qa, args.version)
    except (OSError, ValueError):
        cli.error("Проверьте доступ к папкам и наличие модулей KOTOR I.")
    if args.json:
        print(json.dumps(result, ensure_ascii=False, sort_keys=True))
    else:
        summary(result)


if __name__ == "__main__":
    main()
