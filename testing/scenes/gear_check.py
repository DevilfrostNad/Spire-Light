#!/usr/bin/env python3
"""Проверка детализации K1 на Тарисе, dev.16. Нужны Python 3.11+ и Pillow."""
import argparse
from collections import Counter
import json
import math
from pathlib import Path, PureWindowsPath
import re

from PIL import Image

from module_coverage import plain, read

MODES = {"classic": ("advanced", "kjk.kotor.classic_rtwp"), "ja": ("ja", None)}
REPLACED = {"c_drdprot": "Droid", "pmhc04": "Head", "pmbbm": "Body", "pfbcm": "Body",
            "w_blstrpstl_001": "Weapon", "w_blstrcrbn_002": "Weapon"}
CONTROLS = {"comm_b_m": "Head", "w_vbroshort_001": "Weapon", "pfhc01": "Head",
            "c_drdwar": "Droid", "pfbem": "Body"}
TARGETS = {**REPLACED, **CONTROLS}
COMMON = {"c_drdprot", "w_blstrpstl_001", "w_blstrcrbn_002", "comm_b_m"}
GEAR_CONTROLS = {"c_drdwar", "pfbem", "w_vbroshort_001"}
PRIMARY = COMMON | {"pmbbm", "pmhc04"}
ARMOR = COMMON | {"pfbcm", "pfhc01"}
DETAIL = "people,armor,weapons,droids,stock-only"
ADDED = re.compile(r"detail ([a-zA-Z0-9_]+) kind=(Head|Body|Weapon|Droid) added=[1-9][0-9]*")
KEPT = re.compile(r"preserved (head|body|weapon) ([a-zA-Z0-9_]+) source=external-or-unknown")
SHOTS = ("face0", "face1", "repeat")


def require(ok, message):
    if not ok:
        raise ValueError(message)


def events(log, replacement, silent, required=PRIMARY):
    require(not re.search(r"\bERROR\b|panicked at|runs on stand-ins|the game starts without it", log, re.I),
            "Ошибка KJK или подмена игрового режима")
    added, kept = set(), set()
    for line in log.splitlines():
        event = line.partition("Spire Light ")[2].strip()
        if not event.startswith(("detail ", "preserved ")):
            continue
        require(not silent, "При выключенной детализации есть события обработки моделей")
        if match := ADDED.fullmatch(event):
            name, kind = match[1].lower(), match[2]
            require(name not in TARGETS or TARGETS[name] == kind, "Неверная категория детализации")
            added.add(name)
        elif match := KEPT.fullmatch(event):
            kind, name = match[1], match[2].lower()
            # The wardrobe checks a droid's model pair in the body slot.
            if name in TARGETS:
                require(kind == {"Head": "head", "Body": "body", "Droid": "body", "Weapon": "weapon"}[TARGETS[name]],
                        "Неверная категория сохранённой модели")
            kept.add(name)
        else:
            raise ValueError("Неизвестный формат события детализации")
    if silent:
        return set()
    # Streaming adjacent rooms can add more actors. Validate every event for
    # these models, but never infer a decision for an absent model.
    seen = TARGETS.keys() & (added | kept)
    expected = (REPLACED.keys() & seen) if replacement else set()
    missing = required - seen
    mixed = TARGETS.keys() & added & kept
    wrong = (kept & TARGETS.keys()) ^ expected
    problems = [f"{label} — {', '.join(sorted(names))}" for label, names in (
        ("нет событий", missing), ("оба события", mixed), ("неверная обработка", wrong - missing - mixed)) if names]
    if not added & GEAR_CONTROLS:
        problems.append("Нет штатного контроля оружия, брони или дроида")
    require(not problems, " · ".join(problems))
    return seen


def cameras(log):
    # camera_frame describes the actor camera even in free-camera mode.
    # Match the completed console commands, never the requested script alone.
    poses, dumps = {}, {}
    current = None
    for command in re.findall(r"\bconsole: done: ([^\r\n]+)", log):
        words = command.split(" (", 1)[0].split()
        if words[0] == "camera":
            current = tuple(map(float, words[1:]))
            require(len(current) == 6 and all(map(math.isfinite, current)), "Неверные параметры камеры")
        elif words[0] == "dump" and words[1] in ("s0", "s1"):
            require(current and words[1] not in dumps, "Неоднозначный dump")
            dumps[words[1]] = current
        elif words[0] == "screenshot" and words[1] in SHOTS:
            name = words[1]
            require(current and name not in poses, "Неоднозначный screenshot")
            if name != "repeat":
                require(dumps.get("s" + name[-1]) == current, "Камера изменилась после dump")
            poses[name] = current
    require(tuple(poses) == SHOTS and poses["face0"] != poses["face1"], "Нет двух ракурсов и повторного снимка")
    return tuple(poses.values())


def state(facts, mode):
    sim, pipes, ui = facts["sim"], facts["pipelines"], facts["ui"]
    require(sim["tick"] == 375 and sim["module"] == "tar_m02ac" and sim.get("source", "live") == "live"
            and re.fullmatch("[a-f0-9]{64}", sim["hash"]), "Неверная сцена, такт или хеш")
    require((facts["duel"]["rules"], facts["rtwp"]["mode"]) == MODES[mode], "Неверный режим боя")
    scene = facts.get("scene", {})
    require(sim["script_faults"] == [] and sim["cap_hits"] == 0 and ui["refusals"] == []
            and not scene.get("creature_refusals"), "Сбой симуляции, персонажей или интерфейса")
    require(pipes["total"] > 0 and pipes["waiting"] == pipes["failed"] == 0 and facts["fade"]["alpha"] == 0
            and not facts.get("lifecycle", {}).get("loading_screen"), "Сцена или конвейеры ещё не готовы")
    substitutes = scene.get("missing_texture_stand_ins", {})
    require(isinstance(substitutes, dict) and not any(name.lower().startswith(tuple(TARGETS)) for name in substitutes),
            "Подмена текстуры проверяемой модели")
    camera = facts["camera_frame"]
    require(camera and camera["fov"] > 0 and len(camera["view"]) == len(camera["camera_at"]) == 3,
            "Нет состояния камеры")
    return (sim["hash"], camera), bool(substitutes)


def read_run(folder, mode, profile, replacement, silent, armor=False):
    logs = folder / "home/logs"
    require(all(plain(p, True) for p in (folder, folder / "home", logs)), "Нужны обычные папки запуска")
    runs = [p for p in logs.iterdir() if p.is_dir()]
    require(len(runs) == 1 and plain(runs[0], True), "Нужна ровно одна папка запуска")
    run = runs[0]
    log = re.sub(r"\x1b\[[0-9;]*m", "", read(run / "kjk.log"))
    seen = events(log, replacement, silent, ARMOR if armor else PRIMARY)
    poses = cameras(log)
    meta = folder / "run.json"
    if armor or meta.exists():
        record = json.loads(read(meta))
        require(record["mode"] == mode and record["detail"] == ("off" if silent else DETAIL)
                and record.get("exit_code", 0) == 0, "Настройки запуска не соответствуют проверке")
        if "spire" in record:
            require(record["spire"] == "1.3.0-dev.16", "Неверная версия движка")
        if armor or "args" in record:
            args = record["args"]
            require(isinstance(args, list) and args.count("--profile") == args.count("--stage") == 1
                    and PureWindowsPath(args[args.index("--profile") + 1]).stem == profile
                    and args[args.index("--stage") + 1] == "tar_m02ac", "Неверный профиль или модуль")
            if armor or "--body" in args or "--head" in args:
                body, head = ("pfbcm", "pfhc01") if armor else ("pmbbm", "pmhc04")
                require(args.count("--body") == args.count("--head") == 1
                        and args[args.index("--body") + 1] == body and args[args.index("--head") + 1] == head,
                        "Неверная модель тела или головы")
    states, warnings, sizes = [], 0, set()
    for i, name in enumerate(SHOTS):
        path = folder / (name + ".png")
        require(plain(path), "Нет файла снимка")
        original = run / path.name
        if original.exists():
            require(plain(original) and (original.samefile(path) or original.read_bytes() == path.read_bytes()),
                    "Снимок не соответствует папке запуска")
        with Image.open(path) as image:
            require(image.format == "PNG" and image.mode in ("RGB", "RGBA"), "Нужен цветной PNG")
            image.load()
            sizes.add(image.size)
        if i < 2:
            facts = json.loads(read(run / f"s{i}.json"))["facts"]
            snapshot, warning = state(facts, mode)
            states.append(snapshot)
            warnings += warning
            if "window" in facts["ui"]:
                sizes.add(tuple(facts["ui"]["window"]))
    require(len(sizes) == 1, "Размеры кадров не совпадают")
    return states, poses, sizes.pop(), warnings, seen


def series(root, prefix, profiles, armor):
    cases = [(name, "dev16") for name in profiles]
    if not armor:
        cases += [(name, "silent16") for name in profiles[1::-1]]
    warnings, observed = 0, {mode: Counter() for mode in MODES}
    for mode in MODES:
        reference = None
        for profile, variant in cases:
            folder = root / f"{prefix}{mode}{profile}-tar_m02ac-{variant}"
            label = f"{prefix} / {mode} / {profile} / {variant}"
            try:
                states, poses, size, count, seen = read_run(
                    folder, mode, profile, profile != profiles[0], variant == "silent16", armor)
            except (OSError, KeyError, TypeError, IndexError, ValueError) as error:
                reason = str(error) if type(error) is ValueError else "Файл отсутствует или повреждён"
                raise ValueError(f"{label} · {reason}") from None
            warnings += count
            observed[mode].update(seen)
            if reference is None:
                reference = states, poses, size
                continue
            ref, cameras_ref, size_ref = reference
            require(size == size_ref, f"{label} · изменилось разрешение")
            for i, name in enumerate(SHOTS):
                require(poses[i] == cameras_ref[i], f"{label} · другая свободная камера {name}")
                if i < 2:
                    require(states[i][0] == ref[i][0], f"{label} · другая симуляция {name}")
                    require(states[i][1] == ref[i][1], f"{label} · другая камера персонажа {name}")
    return warnings, observed


def check(root, prefix, profiles, armor_prefix=None):
    prefixes = (prefix,) if armor_prefix is None else (prefix, armor_prefix)
    require(all(re.fullmatch("[a-zA-Z0-9_-]+", name) for name in (*prefixes, *profiles))
            and len({p.lower() for p in profiles}) == len(profiles) == 4
            and len({p.lower() for p in prefixes}) == len(prefixes),
            "Задайте разные префиксы серий и четыре разных имени профилей")
    return [series(root, name, profiles, name == armor_prefix) for name in prefixes]


def main(argv=None):
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("scenes", type=Path)
    cli.add_argument("--prefix", default="gear")
    cli.add_argument("--armor-prefix", help="Отдельные 8 запусков dev16 с --body pfbcm --head pfhc01")
    cli.add_argument("--profiles", nargs=4, default=("base", "models", "materials", "combined"),
                     metavar=("BASE", "REPLACEMENT", "VARIANT2", "VARIANT3"),
                     help="Исходный профиль и три замены. Первые два нужны также без детализации (silent16).")
    args = cli.parse_args(argv)
    reports = check(args.scenes, args.prefix, args.profiles, args.armor_prefix)
    print("Classic и JA · симуляция и камеры совпали внутри каждого режима и серии.")
    print("Основная серия · 12 запусков, 36 снимков. Без детализации событий обработки нет.")
    if args.armor_prefix:
        print("Броня · 8 запусков, 24 снимка. Тело pfbcm, штатная голова pfhc01.")
    print("В каждом активном запуске есть comm_b_m и минимум один штатный образец оружия, брони или дроида.")
    for (count, observed), name, required in zip(reports, (args.prefix, args.armor_prefix), (PRIMARY, ARMOR)):
        print(f"{name} · проверяемые замены {len(required & REPLACED.keys())} · дополнительные модели по запускам")
        for mode, seen in observed.items():
            print(mode, "·", ", ".join(f"{model} {seen[model]}/4" for model in sorted(TARGETS.keys() - required)))
        if count:
            print("Состояний с подменами посторонних текстур —", count)
    print("external-or-unknown подтверждает пропуск обработки. Источник пары и версию EXE журнал не доказывает.")


if __name__ == "__main__":
    try:
        main()
    except ValueError as exc:
        raise SystemExit(str(exc))
