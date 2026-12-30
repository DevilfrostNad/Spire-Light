#!/usr/bin/env python3
"""Проверка отражений на воде в KJK 0.26.1 с патчем Spire Light. Python 3.11+."""
import argparse
import csv
import hashlib
import json
import math
import os
from collections import deque
from pathlib import Path
import re
import struct
import subprocess
import sys
import tempfile
import zlib

MODULES = {"manaan": "manm26aa", "lehon": "unk_m41aa"}
MANAAN = {"surf": (-10, -30, 70, 180, -25, 70), "reel": (7.5, -1.5, 61.3, -125, -14, 75)}
# The entrance camera intersects the player's head and faces inland.
LEHON_SHORE = (56, 147, 25, 135, -9, 75)
SWITCH = "KJK_SPIRE_WATER"
OVERRIDES = {"KJK_LEGACY_BLEND_MERGE": "0", "KJK_WATER": "on", "KJK_RT_REFLECTIONS": "off",
             "KJK_SSR_STRENGTH": "1", "KJK_SPIRE_WATER_FREEZE": "1"}
TIERS = ("half", "full")
MODES = ("off", "on")
TICK = 375
WATER_SHA = "4d67a999bf73a9f5e3bbdf2a8b6b2d98aebeb41b208c1ebd684cd5504a8d2444"
CLOCK = "let water_time = select(globals.time, spire_ocean_time(), is_opaque_water);"
SHADER_LOG = "KJK_SHADER_DIR: the shaders it holds are read from "
SETTINGS = {
    "display.grass": "true",
    "display.mode": "window", "display.size": "1280x720", "display.vsync": "false",
    "display.revision": "1", "display.lighting": "enhanced", "display.pbr": "true",
    "display.msaa": "taa", "display.shadows": "high",
    "display.volumetrics": "high", "display.ambient_occlusion": "high",
    "display.rt_direct": "off", "display.rt_gi": "false", "display.rt_reflections": "false",
    "display.frame_gen": "off", "game.autosave": "false", "feedback.tutorials": "false",
}
PROFILE = '''schema_version = 1
name = "Water Test"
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


def frozen_water(path):
    # The stock diagnostic clock only drives opaque water. Never edit the original.
    path = path.expanduser()
    require(not path.is_symlink() and path.is_file() and path.stat().st_size <= 256 << 10,
            "Нужен обычный файл odyssey_water.wesl.")
    source = path.read_text(encoding="utf-8")
    require(hashlib.sha256(source.encode()).hexdigest() == WATER_SHA and source.count(CLOCK) == 1,
            "Не совпала версия odyssey_water.wesl с патчем Spire Light.")
    return source.replace(CLOCK, "let water_time = spire_ocean_time();").encode()


def run(cmd, work, game, tier="half", mode="off", shaders=None):
    work.mkdir()
    for name in ("home", "store", "saves"):
        (work / name).mkdir()
    (work / "profile.toml").write_text(PROFILE, encoding="utf-8")
    settings = {**SETTINGS, "display.ssr": tier}
    if shaders:
        settings["display.msaa"] = "1"
    (work / "settings.json").write_text(json.dumps(settings), encoding="utf-8")
    env = {k: v for k, v in os.environ.items() if not k.upper().startswith("KJK_")}
    env.update(KJK_KOTOR1=str(game), KJK_HOME=str(work / "home"), KJK_STORE=str(work / "store"),
               KJK_SETTINGS=str(work / "settings.json"), KJK_SAVES=str(work / "saves"),
               KJK_MUTE="1", KJK_MOVIES="0", KJK_UNCAPPED="1", RUST_LOG="info")
    env.update(OVERRIDES, KJK_CAMERA_CSV=str(work / "camera.csv"), KJK_SSR=tier)
    if shaders:
        env["KJK_SHADER_DIR"] = str(shaders)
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

    log = read("kjk.log").decode(errors="replace") + "\n" + output
    return read, log


def lehon_camera(path, offset):
    """The unknown_beach entry shot in tours/showcase.tour, from the owner's RIM."""
    with path.open("rb") as stream:
        require(stream.read(8) == b"RIM V1.0", "Нужен оригинальный unk_m41aa.rim.")
        stream.seek(12)
        count, table = struct.unpack("<II", stream.read(8))
        require(0 < count <= 16384, "Неверная таблица RIM.")
        stream.seek(table)
        entries = struct.iter_unpack("<16sH6xII", stream.read(count * 32))
        found = [(pos, length) for name, kind, pos, length in entries if kind == 2014
                 and name.rstrip(b"\0").lower() == b"module"]
        require(len(found) == 1 and 56 <= found[0][1] <= 8 << 20, "Не найден единственный module.ifo.")
        pos, length = found[0]
        stream.seek(pos)
        doc = stream.read(length)
    require(len(doc) == length and doc[:8] == b"IFO V3.2", "Неверный формат module.ifo.")
    # GFF V3.2, only FLOAT values from the root struct. No extraction to disk.
    structs, ns, fields, nf, labels, nl, _, _, indices, ni = struct.unpack_from("<10I", doc, 8)
    require(ns and structs + 12 * ns <= length and fields + 12 * nf <= length
            and labels + 16 * nl <= length and indices + ni <= length, "Неверные смещения IFO.")
    start, count = struct.unpack_from("<II", doc, structs + 4)
    require(5 <= count <= 4096 and start + 4 * count <= ni, "Неверный корневой блок IFO.")
    values = {}
    for idx in struct.unpack_from(f"<{count}I", doc, indices + start):
        require(idx < nf, "Неверный индекс IFO.")
        kind, label, value = struct.unpack_from("<IIf", doc, fields + 12 * idx)
        require(label < nl, "Неверное имя поля IFO.")
        key = doc[labels + 16*label:labels + 16*(label+1)].rstrip(b"\0").lower()
        if kind == 8 and key.startswith(b"mod_entry_"):
            require(key not in values and math.isfinite(value), "Неверные координаты входа.")
            values[key] = value
    keys = [b"mod_entry_" + s for s in (b"x", b"y", b"z", b"dir_x", b"dir_y")]
    require(all(k in values for k in keys), "В module.ifo нет координат входа.")
    x, y, z, dx, dy = [values[k] for k in keys]
    require(math.hypot(dx, dy) > 0 and max(abs(x), abs(y), abs(z)) < 100000,
            "Неверная точка входа Лехона.")
    return (x, y, z + 1.7, math.degrees(math.atan2(dy, dx)) + offset, -5, 75)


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
    rims = {}
    for key, module in MODULES.items():
        paths = [p for p in dirs[0].iterdir() if p.name.lower() == module + ".rim" and p.is_file()]
        require(len(paths) == 1, f"Нужен modules/{module}.rim.")
        require(not any(p.name.lower() == module + ".mod" for p in dirs[0].iterdir()),
                f"Найден изменённый модуль {module}.mod. Для сравнения нужна чистая установка.")
        rims[key] = paths[0]
    require(a.lehon_yaw is None or -180 <= a.lehon_yaw <= 180, "Поворот камеры от −180 до 180 градусов.")
    # Keep validating the module metadata for both camera choices.
    entry = lehon_camera(rims["lehon"], a.lehon_yaw or 0)
    cameras = {"manaan": MANAAN[a.manaan], "lehon": LEHON_SHORE if a.lehon_yaw is None else entry}
    return exe, game, out, cameras


def command(exe, profile, module, pose):
    camera = " ".join(f"{n:.9g}" for n in pose)
    script = (f"wait world; tick {TICK}; camera {camera}; anim 3; wait 1500ms; wait 90f; "
              "dump before; screenshot water; dump after; wait 32f; screenshot again; dump repeat; quit")
    return [str(exe), "--profile", str(profile), "--lighting", "enhanced", "play",
            "--stage", module, "--headless", "--size", SETTINGS["display.size"],
            "--cmds", script]


def trace_camera(path, pose):
    """Check actual position, orientation and FOV for the tail of the KJK trace."""
    require(path.is_file() and not path.is_symlink() and path.stat().st_size <= 16 << 20,
            "Нет допустимой трассы KJK_CAMERA_CSV.")
    with path.open(encoding="utf-8", newline="") as fp:
        rows = csv.reader(fp)
        require(next(rows, []) == "t,dt,x,y,z,fx,fy,fz,fov".split(","), "Неизвестный формат camera.csv.")
        tail = deque(rows, maxlen=8)
    require(len(tail) == 8, "Недостаточно кадров камеры.")
    x, y, z, yaw, pitch, fov = pose
    yaw, pitch = math.radians(yaw), math.radians(pitch)
    # Game (+Z up) to Bevy (+Y up), allowing KJK's snapped floating origin.
    forward = (math.cos(yaw)*math.cos(pitch), math.sin(pitch), -math.sin(yaw)*math.cos(pitch))
    for row in tail:
        require(len(row) == 9, "Повреждена трасса камеры.")
        data = [float(v) for v in row[2:]]
        require(all(math.isfinite(v) for v in data)
                and all(abs(math.remainder(a-b, step)) < 0.003
                        for a, b, step in zip(data, (x, z, -y), (72, 24, 72)))
                and all(abs(a-b) < 0.0001 for a, b in zip(data[3:6], forward))
                and abs(data[6]-fov) < 0.003, "Фактическая камера KJK не совпала с заданным ракурсом.")
    return data


def snapshot(doc, module, tier, mode):
    facts = doc.get("facts") if isinstance(doc, dict) else None
    require(isinstance(facts, dict), "В дампе отсутствует facts.")
    pipelines = facts.get("pipelines")
    require(isinstance(pipelines, dict) and type(pipelines.get("failed")) is int
            and pipelines["failed"] == 0,
            "Есть ошибки графических конвейеров или нет счётчика KJK.")
    sim, water = facts.get("sim"), facts.get("spire_water")
    require(isinstance(sim, dict) and str(sim.get("module")).lower() == module
            and type(sim.get("tick")) is int and sim["tick"] == TICK
            and isinstance(sim.get("hash"), str) and sim["hash"].strip(),
            "Не подтверждены модуль, такт и хеш состояния.")
    require(isinstance(water, dict) and water.get("enabled") is (mode == "on")
            and water.get("frozen") is True and type(water.get("sdf")) is bool
            and water.get("modern_water") is True and water.get("ssr_active") is True
            and water.get("ssr") == tier, f"Проверь патч. Не подтверждены {mode}, пауза волн, современная вода и SSR {tier}.")
    return sim["hash"], {k: water[k] for k in ("enabled", "frozen", "modern_water", "ssr_active", "ssr", "sdf")}


def capture(work, output, module, pose, tier, mode, shaders=None):
    read, log = run_files(work, output)
    require(not re.search(r"look file:? mod/", log), "Обнаружен сторонний профиль освещения.")
    if shaders:
        require(any(line.endswith(SHADER_LOG + str(shaders)) for line in log.splitlines()),
                "Движок не подтвердил временный KJK_SHADER_DIR.")
    states = [snapshot(json.loads(read(name + ".json")), module, tier, mode)
              for name in ("before", "after", "repeat")]
    require(states[0] == states[1] == states[2], "Состояние симуляции изменилось во время съёмки.")
    actual = trace_camera(work / "camera.csv", pose)
    png = read("water.png")
    check_png(png)
    again = read("again.png")
    check_png(again)
    sim_hash, water = states[0]
    item = dict(mode=mode, sim_hash=sim_hash, camera_bevy=actual, spire_water=water,
                png_sha256=hashlib.sha256(png).hexdigest(), repeat_identical=png == again,
                repeat_sha256=hashlib.sha256(again).hexdigest())
    return item, png


def comparison(report):
    page = Path(__file__).with_name("compare.html").read_text(encoding="utf-8")
    # Only numbers, booleans and fixed keys reach the HTML. No paths or log text.
    pairs = {}
    for location in MODULES:
        for tier in TIERS:
            key = f"{location}-{tier}"
            off, on = [report["runs"][key + "-" + m] for m in MODES]
            pairs[key] = dict(camera=report["cameras"][location], sdf=off["spire_water"]["sdf"],
                              stable=off["repeat_identical"] and on["repeat_identical"],
                              identical=off["png_sha256"] == on["png_sha256"])
    return page.replace("/*REPORT*/null", json.dumps(pairs, allow_nan=False))


def main(args=None):
    cli = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    cli.add_argument("--kjk", required=True, type=Path, help="исполняемый файл KJK с патчем воды")
    cli.add_argument("--game", required=True, type=Path, help="каталог данных KOTOR I")
    cli.add_argument("--out", required=True, type=Path, help="новый каталог вне игры")
    cli.add_argument("--manaan", choices=MANAAN, default="reel", help="ракурс Манаана, по умолчанию reel")
    cli.add_argument("--lehon-yaw", type=int, help="вместо берега взять точку входа с поворотом в градусах")
    cli.add_argument("--freeze-all", type=Path, metavar="WESL",
                     help="исходник odyssey_water.wesl с патчем для остановки полупрозрачной воды без TAA")
    cli.add_argument("--dry-run", action="store_true", help="проверить данные и показать команды без запуска и записи")
    a = cli.parse_args(args)
    exe, game, out, cameras = inputs(a)
    report = dict(kjk="0.26.1", modules=MODULES, cameras=cameras, tick=TICK, animation_seconds=3,
                  manaan=a.manaan, lehon_yaw=a.lehon_yaw, lehon_view="shore" if a.lehon_yaw is None else "entry",
                  settings=SETTINGS.copy(), overrides=OVERRIDES, runs={}, repeat_wait_frames=32,
                  freeze_all=bool(a.freeze_all))
    shader = frozen_water(a.freeze_all) if a.freeze_all else None
    if shader:
        report["settings"]["display.msaa"] = "1"
        report["shader_sha256"] = hashlib.sha256(shader).hexdigest()
    plan = [(loc, tier, mode, f"{loc}-{tier}-{mode}") for loc in MODULES for tier in TIERS for mode in MODES]
    if a.dry_run:
        if shader:
            print("KJK_SHADER_DIR=<temp>/shaders  display.msaa=1", report["shader_sha256"])
        for loc, tier, mode, key in plan:
            cmd = command(exe, f"<temp>/{key}/profile.toml", MODULES[loc], cameras[loc])
            print(f"{key}  KJK_SSR={tier}  {SWITCH}={mode}  KJK_SPIRE_WATER_FREEZE=1  KJK_LEGACY_BLEND_MERGE=0", json.dumps(cmd, ensure_ascii=False))
        return
    images, states = {}, {}
    report["binary_sha256"] = digest(exe)
    with tempfile.TemporaryDirectory(prefix="water-") as temp:
        root = Path(temp).resolve()
        require(not root.is_relative_to(game), "Временный каталог внутри игры.")
        shaders = None
        if shader:
            shaders = root / "shaders"
            shaders.mkdir()
            (shaders / "odyssey_water.wesl").write_bytes(shader)
        version = run([str(exe), "--version"], root / "version", game)
        require(re.search(r"\bv?0\.26\.1\b", version), "Требуется KJK 0.26.1.")
        for n, (loc, tier, mode, key) in enumerate(plan, 1):
            print(f"{n}/{len(plan)}  {key}", flush=True)
            work = root / key
            cmd = command(exe, work / "profile.toml", MODULES[loc], cameras[loc])
            result = run(cmd, work, game, tier, mode, shaders)
            item, images[key] = capture(work, result, MODULES[loc], cameras[loc], tier, mode, shaders)
            if not item["repeat_identical"]:
                print(f"{key} — кадр меняется без переключения. Разницу нельзя приписать только патчу.")
            signature = (item["sim_hash"], item["spire_water"]["sdf"])
            require(states.setdefault(loc, signature) == signature,
                    "Состояние симуляции или карты берега различается между запусками одной сцены.")
            report["runs"][key] = item
            if mode == "on" and images[key] == images[f"{loc}-{tier}-off"]:
                print(f"{loc} / {tier} — PNG совпадают побайтно. Видимых изменений не подтверждено.")
        require(report["binary_sha256"] == digest(exe), "Во время проверки изменился движок.")
    page = comparison(report)
    out.mkdir()
    for key, blob in images.items():
        (out / (key + ".png")).write_bytes(blob)
    (out / "report.json").write_text(json.dumps(report, indent=2, allow_nan=False) + "\n", encoding="utf-8")
    (out / "compare.html").write_text(page, encoding="utf-8")
    print("Открой compare.html в каталоге результата.")


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, RuntimeError, subprocess.SubprocessError, struct.error, csv.Error) as exc:
        sys.exit(f"Проверка прервана. {exc}")
