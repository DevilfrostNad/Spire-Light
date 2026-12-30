#!/usr/bin/env python3
"""Парные кадры первой секции «Эндар Спайр». Python 3.11+, KJK 0.26.1."""
import argparse
import hashlib
import io
import json
import os
from pathlib import Path
import re
import stat
import subprocess
import sys
import tempfile
import tomllib
import zipfile
import zlib

CAMERAS = {"spire_hall": "12.8 89.1 0.3 -180 0 80",
           "spire_bridge": "26.7 148.2 1.6 -11.5 -16 80"}
SETTINGS = {
    "display.mode": "window", "display.size": "1280x720", "display.vsync": "false",
    "display.revision": "1", "display.lighting": "enhanced", "display.pbr": "true",
    "display.msaa": "taa", "display.shadows": "high", "display.ssr": "half",
    "display.volumetrics": "high", "display.ambient_occlusion": "high",
    "display.rt_direct": "off", "display.rt_gi": "false", "display.rt_reflections": "false",
    "display.frame_gen": "off", "game.autosave": "false", "feedback.tutorials": "false",
}
PROFILE = '''schema_version = 1
name = "Spire Test"
game = "k1"
[[layers]]
kind = "install"
name = "install"
[[layers]]
kind = "override"
name = "override"
enabled = false
[[layers]]
kind = "workshop"
name = "workshop"
enabled = false
'''
MEMBER = re.compile(r"mod\.toml|README\.md|lighting/kinds\.toml|looks/end_m01a[ab]\.toml|"
                    r"override/lhr_[a-z0-9]{1,10}_(?:n|rm|e|h)\.(?:tga|txi)")


def require(ok, message):
    if not ok:
        raise ValueError(message)


def read_mod(path):
    require(path.is_file() and path.stat().st_size <= 128 << 20, "Ожидается ZIP до 128 МиБ.")
    raw = path.read_bytes()
    with zipfile.ZipFile(io.BytesIO(raw)) as archive:
        infos = archive.infolist()
        require(0 < len(infos) <= 256 and sum(i.file_size for i in infos) <= 256 << 20,
                "Недопустимый размер сборки.")
        files = {}
        for i in infos:
            name = i.filename
            require(MEMBER.fullmatch(name) and name == i.orig_filename and name not in files
                    and stat.S_IFMT(i.external_attr >> 16) in (0, stat.S_IFREG)
                    and i.compress_type in (zipfile.ZIP_STORED, zipfile.ZIP_DEFLATED)
                    and not i.flag_bits & 1 and i.file_size <= 17 << 20,
                    "Посторонний файл, ссылка, дубликат или недопустимый размер.")
            files[name] = archive.read(i)
        required = {"mod.toml", "lighting/kinds.toml", "looks/end_m01aa.toml", "looks/end_m01ab.toml"}
        require(required <= files.keys(), "Неполная сборка Spire Light.")
        data = {n: tomllib.loads(files[n].decode()) for n in required}
        manifest = data["mod.toml"]
        mod = manifest.get("mod")
        require(isinstance(mod, dict) and mod.get("id") in ("spire-light-full", "spire-light-lite")
                and mod.get("game") == "k1" and mod.get("engine_api") == "0.4"
                and manifest.get("capabilities") == {"assets": True, "lighting": True},
                "Неверная игра, идентификатор или разрешения мода.")
        require(data["looks/end_m01aa.toml"] and any(n.endswith("_n.tga") for n in files),
                "Отсутствуют настройки или карты нормалей.")
        return files, mod["id"], hashlib.sha256(raw).hexdigest()


def command(exe, profile, scene):
    script = (f"wait world; wait 1500ms; wait 90f; camera {CAMERAS[scene]}; "
              f"wait 32f; screenshot {scene}; quit")
    return [str(exe), "--profile", str(profile), "play", "--stage", "end_m01aa",
            "--walk", "--headless", "--size", SETTINGS["display.size"], "--cmds", script]


def run(argv, work, game, fitted="auto"):
    env = {k: v for k, v in os.environ.items() if not k.upper().startswith("KJK_")}
    env.update(KJK_KOTOR1=str(game), KJK_HOME=str(work / "home"), KJK_MUTE="1",
               KJK_SETTINGS=str(work / "settings.json"), KJK_SAVES=str(work / "saves"),
               KJK_MOVIES="0", KJK_UNCAPPED="1", RUST_LOG="info")
    if fitted != "auto":
        env["KJK_FITTED_LIGHTS"] = fitted
    proc = subprocess.run(argv, cwd=work, env=env, stdin=subprocess.DEVNULL,
                          capture_output=True, timeout=300, encoding="utf-8", errors="replace")
    require(proc.returncode == 0, f"KJK завершился с кодом {proc.returncode}. {proc.stderr[-500:]}")
    return proc.stdout + "\n" + proc.stderr


def frame(work, output, scene, expected):
    output = re.sub(r"\x1b\[[0-9;]*m", "", output)
    locations = set(re.findall(r"^run folder:[ \t]*(.+)$", output, re.M | re.I))
    require(len(locations) == 1, "Не найдена однозначная папка запуска KJK.")
    folder = (work / locations.pop().strip()).resolve(strict=True)
    require(folder.is_relative_to(work), "Папка запуска вне тестового каталога.")
    log, image = folder / "kjk.log", folder / (scene + ".png")
    require(all(p.is_file() and not p.is_symlink() for p in (log, image)),
            "Не найден журнал или PNG.")
    trace = log.read_text(encoding="utf-8", errors="replace") + "\n" + output
    trace = re.sub(r"\x1b\[[0-9;]*m", "", trace)
    looks = set(re.findall(r"look file: mod/([^/\r\n]+)/looks/end_m01aa\.toml", trace))
    require("look file mod/" not in trace and looks == ({expected} if expected else set()),
            f"Профиль не подтверждён. Ожидался слой {expected or 'без мода'}.")
    data = image.read_bytes()
    require(data.startswith(b"\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x05\x00\x00\x00\x02\xd0")
            and data.endswith(b"IEND\xaeB\x60\x82"), "Нужен PNG 1280×720.")
    return data


def main(args=None):
    cli = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    cli.add_argument("--kjk", required=True, type=Path, help="исполняемый файл kjk или kjk.exe")
    cli.add_argument("--game", required=True, type=Path, help="папка KOTOR I с chitin.key")
    cli.add_argument("--mod", required=True, type=Path, help="доверенный ZIP Spire Light Full или Lite")
    cli.add_argument("--out", required=True, type=Path, help="новый каталог вне игры")
    cli.add_argument("--fitted-lights", choices=("auto", "on", "off"), default="auto",
                     help="светильники KJK для обоих вариантов, по умолчанию выбор движка")
    cli.add_argument("--dry-run", action="store_true", help="проверить входные данные без запуска и записи")
    a = cli.parse_args(args)
    exe, game, out = (p.expanduser().resolve() for p in (a.kjk, a.game, a.out))
    require(exe.is_file() and os.access(exe, os.X_OK) and exe.name.lower() in ("kjk", "kjk.exe"),
            "Укажи доверенный исполняемый файл KJK.")
    require(game.is_dir() and {"chitin.key", "dialog.tlk"} <=
            {p.name.lower() for p in game.iterdir() if p.is_file()}, "Не найден каталог данных KOTOR I.")
    require(any(p.name.lower() == "modules" and p.is_dir()
                and any(f.name.lower() == "end_m01aa.rim" and f.is_file() for f in p.iterdir())
                for p in game.iterdir()), "Не найден модуль KOTOR I modules/end_m01aa.rim.")
    require(out.parent.is_dir() and not out.exists() and not out.is_relative_to(game)
            and not a.out.expanduser().is_symlink(), "Нужен новый каталог вне игры с существующим родителем.")
    files, mid, digest = read_mod(a.mod.expanduser())
    print(mid, digest, "fitted-lights", a.fitted_lights)
    if a.dry_run:
        for scene in CAMERAS:
            for case in ("off", "on"):
                print(json.dumps(command(exe, f"<temp>/{case}.toml", scene), ensure_ascii=False))
        return
    results = {}
    with tempfile.TemporaryDirectory(prefix="spire-") as temp:
        root = Path(temp).resolve()
        require(not root.is_relative_to(game), "Временный каталог внутри игры.")
        for name, blob in files.items():
            dest = root / "mod" / name
            dest.parent.mkdir(parents=True, exist_ok=True)
            dest.write_bytes(blob)
        version = run([str(exe), "--version"], root, game).strip()
        require(re.search(r"\bv?0\.26\.1\b", version), "Нужна версия KJK 0.26.1.")
        for scene in CAMERAS:
            for case in ("off", "on"):
                key = f"{scene}-{case}"
                print(key, flush=True)
                work = root / key
                (work / "home").mkdir(parents=True)
                (work / "saves").mkdir()
                profile = work / (case + ".toml")
                layer = f'[[layers]]\nkind = "mod_folder"\nname = "{mid}"\npath = "../mod"\n'
                profile.write_text(PROFILE + (layer if case == "on" else ""), encoding="utf-8")
                (work / "settings.json").write_text(json.dumps(SETTINGS), encoding="utf-8")
                trace = run(command(exe, profile, scene), work, game, a.fitted_lights)
                results[key] = frame(work, trace, scene, mid if case == "on" else None)
            require(results[scene + "-on"] != results[scene + "-off"],
                    f"{scene} с модом и без него совпали побайтно. Проверь загрузку мода.")
        require(results["spire_hall-off"] != results["spire_bridge-off"], "Оба ракурса совпали.")
    out.mkdir()
    for key, blob in results.items():
        (out / (key + ".png")).write_bytes(blob)
    report = dict(mod=mid, zip_sha256=digest, settings=SETTINGS, cameras=CAMERAS,
                  kjk="0.26.1", module="end_m01aa", fitted_lights=a.fitted_lights,
                  png_sha256={k: hashlib.sha256(v).hexdigest() for k, v in results.items()})
    (out / "report.json").write_text(json.dumps(report, indent=2) + "\n", encoding="utf-8")


if __name__ == "__main__":
    try:
        main()
    except (ValueError, OSError, RuntimeError, subprocess.SubprocessError, zipfile.BadZipFile, zlib.error) as exc:
        sys.exit(f"Проверка прервана. {exc}")
