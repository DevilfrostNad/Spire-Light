#!/usr/bin/env python3
"""Парные кадры моделей Spire Light 0.7.0 на «Эндар Спайр». KJK 0.26.1, Python 3.11+."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import struct
import subprocess
import sys
import tempfile
import zlib

MODULE = "end_m01aa"
BODY, HEAD = "pmbbm", "pmha01"
TICKS = (375, 1000, 2000)
MODES = ("off", "on")
SWITCH = "KJK_SPIRE_MODELS"
SETTINGS = {
    "display.grass": "true",
    "display.mode": "window", "display.size": "1280x720", "display.vsync": "false",
    "display.revision": "1", "display.lighting": "enhanced", "display.pbr": "true",
    "display.msaa": "taa", "display.shadows": "high",
    "display.ssr": "off", "display.ambient_occlusion": "high",
    "display.rt_direct": "off", "display.rt_gi": "false", "display.rt_reflections": "false",
    "display.frame_gen": "off", "game.autosave": "false", "feedback.tutorials": "false",
}
PROFILE = '''schema_version = 1
name = "Models Test"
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


def require(ok, message):
    if not ok:
        raise ValueError(message)


def digest(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def run(cmd, work, game, mode):
    work.mkdir()
    for name in ("home", "store", "saves"):
        (work / name).mkdir()
    (work / "profile.toml").write_text(PROFILE, encoding="utf-8")
    (work / "settings.json").write_text(json.dumps(SETTINGS), encoding="utf-8")
    env = {k: v for k, v in os.environ.items() if not k.upper().startswith("KJK_")}
    env.update(KJK_KOTOR1=str(game), KJK_HOME=str(work / "home"), KJK_STORE=str(work / "store"),
               KJK_SETTINGS=str(work / "settings.json"), KJK_SAVES=str(work / "saves"),
               KJK_MUTE="1", KJK_MOVIES="0", KJK_UNCAPPED="1", RUST_LOG="info")
    env[SWITCH] = mode
    proc = subprocess.run(cmd, cwd=work, env=env, stdin=subprocess.DEVNULL,
                          capture_output=True, timeout=300, encoding="utf-8", errors="replace")
    require(proc.returncode == 0, f"KJK завершился с кодом {proc.returncode}. {proc.stderr[-500:]}")
    return re.sub(r"\x1b\[[0-9;]*m", "", proc.stdout + "\n" + proc.stderr)


def check_png(data):
    require(data.startswith(b"\x89PNG\r\n\x1a\n"), "Неверная сигнатура PNG.")
    pos, pixels = 8, False
    while pos + 12 <= len(data):
        size, kind = struct.unpack_from(">I4s", data, pos)
        end = pos + 8 + size
        require(end + 4 <= len(data) and zlib.crc32(data[pos+4:end]) ==
                int.from_bytes(data[end:end+4], "big"), "Повреждён PNG.")
        if pos == 8:
            require(kind == b"IHDR" and size == 13 and
                    struct.unpack_from(">II", data, pos + 8) == (1280, 720), "Нужен PNG 1280×720.")
        pixels |= kind == b"IDAT" and size > 0
        pos = end + 4
        if kind == b"IEND":
            require(pixels and size == 0 and pos == len(data), "Неверное окончание PNG.")
            return
    raise ValueError("Неполный PNG.")


def run_files(work, output):
    paths = set(re.findall(r"^run folder:[ \t]*(.+)$", output, re.I | re.M))
    require(len(paths) == 1, "Не найдена однозначная папка запуска KJK.")
    folder = (work / paths.pop().strip()).resolve(strict=True)
    require(folder.is_relative_to(work), "Папка запуска вне временного каталога.")

    def read(name):
        p = folder / name
        require(not p.is_symlink() and p.is_file() and p.stat().st_size <= 64 << 20,
                f"Отсутствует или не подходит {name}.")
        return p.read_bytes()

    log = output
    if (folder / "kjk.log").is_file():
        log += "\n" + read("kjk.log").decode(errors="replace")
    return read, log


def inputs(a):
    exe, game, out = (p.expanduser().resolve() for p in (a.kjk, a.game, a.out))
    require(exe.is_file() and os.access(exe, os.X_OK) and exe.name.lower() in ("kjk", "kjk.exe"),
            "Укажи доверенный файл kjk или kjk.exe.")
    require(game.is_dir() and {"chitin.key", "dialog.tlk"} <=
            {p.name.lower() for p in game.iterdir() if p.is_file()}, "Не найден каталог данных KOTOR I.")
    require(out.parent.is_dir() and not out.exists() and not a.out.expanduser().is_symlink()
            and not out.is_relative_to(game), "Нужен новый каталог вне игры с существующим родителем.")
    dirs = [p for p in game.iterdir() if p.name.lower() == "modules" and p.is_dir()]
    require(len(dirs) == 1, "Не найден однозначный каталог modules.")
    module = MODULE
    paths = [p for p in dirs[0].iterdir() if p.name.lower() == module + ".rim" and p.is_file()]
    require(len(paths) == 1, f"Нужен modules/{module}.rim.")
    require(not any(p.name.lower() == module + ".mod" for p in dirs[0].iterdir()),
            f"Найден изменённый модуль {module}.mod. Для сравнения нужна чистая установка.")
    return exe, game, out


def command(exe, profile):
    script = ["wait world"]
    for tick in TICKS:
        script.extend([f"tick {tick}", f"anim {tick / 125:g}", "wait 1500ms", "wait 60f",
                       f"dump before{tick}", f"screenshot shot{tick}", f"dump after{tick}"])
    return [str(exe), "--profile", str(profile), "--lighting", "enhanced", "play",
            "--stage", MODULE, "--body", BODY, "--head", HEAD, "--headless",
            "--size", SETTINGS["display.size"], "--cmds", "; ".join(script + ["quit"])]


ADDED = re.compile(r"Spire Light ([^\s/]+)/([^\s/]+) added vertices: "
                   r"face=([0-9]+) hair=([0-9]+) cloth=([0-9]+)\b")


def details(log):
    # Store only matching messages, never the whole log or machine-specific paths.
    clean = re.sub(r"\x1b\[[0-9;]*m", "", log)
    messages, changed = [], set()
    for match in ADDED.finditer(clean):
        messages.append(match[0])
        body, head, *counts = match.groups()
        if (body.lower(), head.lower()) == (BODY, HEAD):
            changed.update(part for part, count in zip(("face", "hair", "cloth"), counts)
                           if int(count) > 0)
    return list(dict.fromkeys(messages)), sorted(changed)


def state(data, tick):
    doc = json.loads(data)
    facts = doc.get("facts") if isinstance(doc, dict) else None
    sim = facts.get("sim") if isinstance(facts, dict) else None
    require(isinstance(sim, dict) and str(sim.get("module")).lower() == MODULE
            and sim.get("tick") == tick and isinstance(sim.get("hash"), str) and sim["hash"].strip(),
            f"Дамп KJK не подтверждает модуль и состояние на такте {tick}.")
    return sim["hash"]


def main(args=None):
    cli = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    cli.add_argument("--kjk", required=True, type=Path, help="клиент KJK с патчем 0.7.0")
    cli.add_argument("--game", required=True, type=Path, help="каталог данных KOTOR I")
    cli.add_argument("--out", required=True, type=Path, help="новый каталог вне игры")
    cli.add_argument("--dry-run", action="store_true", help="проверить пути и показать план без запуска")
    a = cli.parse_args(args)
    exe, game, out = inputs(a)
    if a.dry_run:
        for mode in MODES:
            print(f"{SWITCH}={mode}", json.dumps(command(exe, f"<temp>/{mode}/profile.toml"),
                                                ensure_ascii=False))
        return
    images, states, logs, changed = {}, {}, {}, {}
    binary = digest(exe)
    with tempfile.TemporaryDirectory(prefix="spire-models-", dir=out.parent) as temp:
        for mode in MODES:
            print(f"{SWITCH}={mode}", flush=True)
            work = Path(temp).resolve() / mode
            output = run(command(exe, work / "profile.toml"), work, game, mode)
            read, log = run_files(work, output)
            logs[mode], changed[mode] = details(log)
            for tick in TICKS:
                hashes = [state(read(f"{tag}{tick}.json"), tick) for tag in ("before", "after")]
                require(hashes[0] == hashes[1] == states.setdefault(tick, hashes[0]),
                        f"На такте {tick} отличаются состояния симуляции.")
                png = read(f"shot{tick}.png")
                check_png(png)
                images[f"{tick}-{mode}.png"] = png
            require(binary == digest(exe), "Во время проверки изменился клиент.")
    verified = not logs["off"] and bool(changed["on"])
    report = dict(module=MODULE, body=BODY, head=HEAD, binary_sha256=binary, sim_hash=states,
                  added_parts=changed, target_geometry_logged=verified,
                  png_sha256={k: hashlib.sha256(v).hexdigest() for k, v in images.items()})
    out.mkdir()
    for name, blob in images.items():
        (out / name).write_bytes(blob)
    for mode, lines in logs.items():
        (out / f"{mode}.log").write_text("".join(line + "\n" for line in lines), encoding="utf-8")
    (out / "report.json").write_text(json.dumps(report, indent=2) + "\n", encoding="utf-8")
    print(f"Сохранено пар кадров: {len(TICKS)}. {out}")
    if verified:
        print("Для указанной модели журнал подтверждает добавление вершин в " + ", ".join(changed["on"]))
    else:
        print("Изменение геометрии выбранной модели не подтверждено. Проверь off.log и on.log.")


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, RuntimeError, subprocess.SubprocessError, struct.error) as exc:
        sys.exit(f"Проверка прервана. {exc}")
