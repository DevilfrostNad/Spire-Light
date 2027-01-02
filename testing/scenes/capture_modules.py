#!/usr/bin/env python3
"""Локальная съёмка модулей K1 для module_coverage.py. Python 3.11+, Spire dev.16 или dev.17."""
import argparse
import json
import os
from pathlib import Path
import re
import runpy
import shutil
import subprocess
import tomllib

import module_coverage as coverage

ENGINE = runpy.run_path(str(Path(__file__).resolve().parents[2] / "installer/engine/build.py"))
SPIRE = "1.3.0-dev.16"
CLIP_SPIRE = "1.3.0-dev.17"
SUPPORTED = (SPIRE, CLIP_SPIRE)
DETAIL = "people,armor,weapons,droids,stock-only"
SCRIPT = "wait world; tick 375; wait 4s; wait 85f; dump view; screenshot view; quit"
RESERVE = 12 << 30


def require(ok, message):
    if not ok:
        raise ValueError(message)


def unique_fields(pairs):
    fields = dict(pairs)
    require(len(fields) == len(pairs), "Повторяющиеся поля в метаданных сборки.")
    return fields


def verify_engine(folder, digest):
    exe = folder / "kjk.exe"
    require(re.fullmatch("[0-9a-f]{64}", digest) and coverage.plain(exe) and ENGINE["sha"](exe) == digest,
            "SHA-256 kjk.exe не совпадает.")
    ENGINE["check_exe"](exe)
    manifest = json.loads(coverage.read(folder / "SPIRE-ENGINE.json"), object_pairs_hook=unique_fields)
    version = coverage.obj(manifest).get("spire")
    require(version in SUPPORTED, "Нужна сборка Spire Light dev.16 или dev.17.")
    expected = dict(engine=ENGINE["ENGINE"], spire=version, commit=ENGINE["COMMIT"], sha256=digest,
                    portraits_sha256=ENGINE["PORTRAIT_SHA"])
    for key in ("patch detail edges photo controls speech guard progress voice_cache equipment labels "
                "container swap pair tap arrows stock_heads stock_people stock_gear").split():
        expected[key + "_sha256"] = ENGINE[key.upper() + "_SHA"]
    if version == CLIP_SPIRE:
        expected["clip_catalog_sha256"] = ENGINE["CLIP_SHA"]
    require(manifest == expected, f"Нужен проверенный манифест Spire Light {version}.")
    return exe, version


def game(root, second):
    for folder in (root, root / "GameData", root / "steamassets"):
        if (folder / "modules").is_dir() and all((folder / f).is_file() for f in ("chitin.key", "dialog.tlk")):
            is_k2 = (root / "swkotor2.exe").is_file() or (
                not (root / "swkotor.exe").is_file() and (folder / "streamvoice").is_dir())
            require(is_k2 == second, "Проверьте порядок каталогов KOTOR I и II.")
            return folder / "modules"
    raise ValueError("Нужны chitin.key, dialog.tlk и modules обеих игр.")


def prepare(a):
    require(1 <= a.timeout <= 100 and (a.limit is None or a.limit > 0), "Проверьте --timeout и --limit.")
    require(a.mode != "ja" or a.ja, "Для режима ja укажите --ja.")
    for key in ("engine", "k1", "k2", "profile", "settings", "ja", "shaders"):
        path = getattr(a, key)
        if path is not None:
            require(coverage.plain(path, key not in ("profile", "settings")), "Недопустимый источник.")
            setattr(a, key, path.resolve(strict=True))
    a.sha256 = a.sha256.lower()
    a.exe, a.spire = verify_engine(a.engine, a.sha256)
    a.modules = game(a.k1, False)
    game(a.k2, True)
    if a.ja:
        require(any((p / "base/assets0.pk3").is_file() for p in (a.ja, a.ja / "GameData")),
                "Не найдены данные Jedi Academy.")
    require(a.profile.suffix.lower() == ".toml" and a.settings.suffix.lower() == ".json",
            "Нужны профиль TOML и настройки JSON.")
    profile = tomllib.loads(coverage.read(a.profile))
    require(profile.get("schema_version") == 1 and profile.get("game") == "k1", "Нужен профиль K1.")
    settings = json.loads(coverage.read(a.settings))
    require(isinstance(settings, dict) and all(isinstance(v, str) for v in settings.values()),
            "Нужен словарь настроек KJK.")
    settings.update({"display.size": "1280x720", "display.mode": "window", "display.vsync": "false",
                     "display.frame_limit": "0", "display.lighting": "enhanced", "display.pbr": "true",
                     "display.msaa": "4", "display.frame_gen": "off", "game.autosave": "false", "feedback.tutorials": "false",
                     "game.combat_mode": "ja" if a.mode == "ja" else "kjk.kotor.classic_rtwp",
                     "game.saber_rules": "ja" if a.mode == "ja" else "advanced"})
    if a.mode == "ja":
        settings["install.ja"] = str(a.ja)
    require(not os.path.lexists(a.out), "Выберите новую папку результатов.")
    if os.path.lexists(a.cache):
        require(coverage.plain(a.cache, True) and all(coverage.plain(p, True) and
                p.name in {"bake", "cache", "import", "mod-assets-v3", "warmup"} for p in a.cache.iterdir()),
                "Укажите отдельный каталог кэша KJK.")
    a.out, a.cache = a.out.resolve(), a.cache.resolve()
    protected = [a.k1, a.k2, a.engine, a.ja, a.shaders]
    for src in (a.profile, a.settings):
        if src.parent.name.lower() in ("profiles", "user"):
            protected.append(src.parent)
    if a.engine.parent.name.lower() == "app":
        protected.append(a.engine.parent.parent)
    for dest in (a.out, a.cache):
        require(dest.parent.is_dir() and not any(p and dest.is_relative_to(p) for p in protected),
                "Выберите существующую родительскую папку вне установок.")
    require(not (a.out.is_relative_to(a.cache) or a.cache.is_relative_to(a.out)), "Разделите кэш и результаты.")
    names = a.module if a.module else coverage.obj(json.loads(coverage.read(a.missing))).get("missing")
    available = coverage.inventory(a.modules)
    require(isinstance(names, list) and all(isinstance(m, str) and m.lower() in available for m in names),
            "В списке есть недоступный модуль KOTOR I или неверная сводка.")
    return list(dict.fromkeys(m.lower() for m in names))[:a.limit], settings


def capture(a, module, settings):
    folder = a.out / (module + "-" + a.mode)
    folder.mkdir()
    (folder / "home").mkdir()
    (folder / "saves").mkdir()
    cfg = folder / "settings.json"
    cfg.write_text(json.dumps(settings, ensure_ascii=False), encoding="utf-8")
    env = {k: v for k, v in os.environ.items() if not k.upper().startswith("KJK_")}
    env.update(KJK_HOME=str(folder / "home"), KJK_SAVES=str(folder / "saves"), KJK_STORE=str(a.cache),
               KJK_SETTINGS=str(cfg), KJK_KOTOR1=str(a.k1), KJK_KOTOR2=str(a.k2), RUST_LOG="info",
               KJK_SPIRE_DETAIL=DETAIL, KJK_SPIRE_MODELS="off", KJK_SPIRE_PORTRAITS="on", KJK_SPIRE_GRASS="full",
               KJK_LEGACY_BLEND_MERGE="0", KJK_SPIRE_LAYER_GUARD="on",
               KJK_MOVIES="0", KJK_MUTE="1", KJK_UNCAPPED="1", KJK_NO_SPLASH="1")
    if a.mode == "ja":
        env["KJK_JA"] = str(a.ja)
    if a.shaders:
        env["KJK_SHADER_DIR"] = str(a.shaders)
    cmd = [str(a.exe), "--profile", str(a.profile), "play", "--stage", module, "--walk", "--moves", "48s yaw 0",
           "--headless", "--size", "1280x720", "--cmds", SCRIPT]
    record = dict(module=module, mode=a.mode, spire=a.spire, sha256=a.sha256, detail=DETAIL, exit_code=-1)
    run = folder / "run.json"
    run.write_text(json.dumps(record), encoding="utf-8")  # An interrupted run must not count.
    with (folder / "console.txt").open("xb") as log:
        try:
            result = subprocess.run(cmd, cwd=folder, env=env, stdin=subprocess.DEVNULL, stdout=log,
                                    stderr=subprocess.STDOUT, timeout=a.timeout)
        except subprocess.TimeoutExpired:
            return "тайм-аут"
    record["exit_code"] = result.returncode
    run.write_text(json.dumps(record), encoding="utf-8")
    if result.returncode:
        return f"код выхода {result.returncode}"
    report = coverage.collect(a.modules, [folder], a.spire)
    if not any(rows.get(module, {}).get(a.mode) == "frame" for rows in report["planets"].values()):
        return "кадр не подтверждён"
    return None


def main(argv=None):
    cli = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    for name in ("engine", "k1", "k2", "profile", "settings", "out", "cache"):
        cli.add_argument("--" + name, required=True, type=Path)
    cli.add_argument("--sha256", required=True, help="Ожидаемая SHA-256 kjk.exe")
    selection = cli.add_mutually_exclusive_group(required=True)
    selection.add_argument("--module", action="append", help="Идентификатор модуля, можно повторять")
    selection.add_argument("--missing", type=Path, help="JSON от module_coverage.py, поле missing")
    cli.add_argument("--mode", choices=("classic", "ja"), default="classic")
    cli.add_argument("--ja", type=Path)
    cli.add_argument("--shaders", type=Path)
    cli.add_argument("--timeout", type=int, default=100, help="Секунд на модуль, от 1 до 100")
    cli.add_argument("--limit", type=int)
    cli.add_argument("--dry-run", action="store_true", help="Проверить источники без записи и запуска игры")
    a = cli.parse_args(argv)
    modules, settings = prepare(a)
    if a.dry_run or not modules:
        print(a.spire, a.mode, len(modules), *modules)
        return 0
    failures = 0
    for index, module in enumerate(modules, 1):
        require(all(shutil.disk_usage(p).free > RESERVE for p in (a.out.parent, a.cache.parent)),
                "Остановлено. Для результатов и кэша нужно более 12 ГиБ свободного места.")
        if index == 1:
            a.out.mkdir()
            a.cache.mkdir(exist_ok=True)
        error = capture(a, module, settings)
        failures += bool(error)
        print(f"{index}/{len(modules)} {module} {a.mode} · {error or 'кадр записан'}", flush=True)
    return int(bool(failures))


if __name__ == "__main__":
    try:
        raise SystemExit(main())
    except ValueError as error:
        raise SystemExit(str(error))
    except OSError as error:
        raise SystemExit(f"Ошибка доступа к файлам или запуска KJK ({error.errno}).")
