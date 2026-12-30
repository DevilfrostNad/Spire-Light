#!/usr/bin/env python3
"""Поворот камеры на 180° в KJK 0.26.1 с патчем объёмного света Spire Light 0.6.0. Python 3.11+."""
import argparse
import csv
import hashlib
import json
import math
import os
from pathlib import Path
import re
import struct
import subprocess
import sys
import tempfile
import zlib

MODULES = {"upper": "tar_m02ae", "cantina": "tar_m03ae", "arena": "tat_m17aa"}
# Both cantinas share the same central passage. The original upper
# benchmark sits above the ceiling, the lower entry intersects an actor.
PASSAGE = (110, 116.5, 1.65, 90, -5, 75)
BASE_CAMERAS = {"upper": (108, 95, 9, 90, -30, 70), "arena": (75, 160, 14, -40, -30, 60)}
TICKS = {"upper": 375, "cantina": 375, "arena": 650}
SWITCH = "KJK_SPIRE_VOLUMETRICS"
TIERS = {"low": 10, "high": 16}
MODES = ("off", "on")
ANGLES = tuple(range(0, 181, 30))
OVERRIDES = {
    "KJK_LEGACY_BLEND_MERGE": "0",
    "KJK_AA": "taa", "KJK_FOG_GRID": "off", "KJK_SS_OPT": "on", "KJK_RAYS": "off",
    "KJK_VOLUMETRICS_STRENGTH": "1", "KJK_SSR": "off",
}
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
name = "Volumetric Test"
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


def run(cmd, work, game, tier="low", mode="off", lights="live"):
    work.mkdir()
    for name in ("home", "store", "saves"):
        (work / name).mkdir()
    (work / "profile.toml").write_text(PROFILE, encoding="utf-8")
    (work / "settings.json").write_text(json.dumps({**SETTINGS, "display.volumetrics": tier}), encoding="utf-8")
    env = {k: v for k, v in os.environ.items() if not k.upper().startswith("KJK_")}
    env.update(KJK_KOTOR1=str(game), KJK_HOME=str(work / "home"), KJK_STORE=str(work / "store"),
               KJK_SETTINGS=str(work / "settings.json"), KJK_SAVES=str(work / "saves"),
               KJK_MUTE="1", KJK_MOVIES="0", KJK_UNCAPPED="1", RUST_LOG="info")
    env.update(OVERRIDES, KJK_CAMERA_CSV=str(work / "camera.csv"), KJK_VOLUMETRICS=tier)
    if lights == "live":
        env["KJK_FITTED_LIGHTS"] = "on"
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


def entrance(path):
    """KJK tour entry pose for the Lower City cantina. Read only the owner's local metadata."""
    with path.open("rb") as stream:
        require(stream.read(8) == b"RIM V1.0", "Нужен оригинальный tar_m03ae.rim.")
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
            "Неверная точка входа кантины.")
    return (x, y, z + 1.7, math.degrees(math.atan2(dy, dx)), -5, 75)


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
    module = MODULES[a.scene]
    paths = [p for p in dirs[0].iterdir() if p.name.lower() == module + ".rim" and p.is_file()]
    require(len(paths) == 1, f"Нужен modules/{module}.rim.")
    require(not any(p.name.lower() == module + ".mod" for p in dirs[0].iterdir()),
            f"Найден изменённый модуль {module}.mod. Для сравнения нужна чистая установка.")
    if a.scene == "arena" or a.reference_camera:
        x, y, z, yaw, pitch, fov = entrance(paths[0]) if a.scene == "cantina" else BASE_CAMERAS[a.scene]
    else:
        x, y, z, yaw, pitch, fov = PASSAGE
    cameras = [(x, y, z, yaw - 90 + angle, pitch, fov) for angle in ANGLES]
    return exe, game, out, cameras


def command(exe, profile, scene, cameras):
    """Four processes per scene. Keep camera history within each seven-shot sequence."""
    module = MODULES[scene]
    tick = TICKS[scene]
    stage = [module]
    script = ["wait world"]
    if scene == "arena":
        # KJK bench::anchorhead_brawl. Hold again instead of letting the benchmark run on.
        stage = ["arena@" + module, "--class", "jedi"]
        foes = ("g_darkjedi01", "g_darkjedi03", "g_sithtroop01", "g_sithtroop05",
                "g_darkjedi01", "g_sithtroop01", "g_mandalor01", "g_sithtroop05")
        script.extend(["tick 400", "arena god"])
        script.extend("arena spawn " + foe for foe in foes * 5)
        script.append("wait 10f")
    script.extend([f"tick {tick}", f"anim {tick / 125:g}", "wait 1500ms"])
    for angle, pose in zip(ANGLES, cameras, strict=True):
        camera = " ".join(f"{n:.9g}" for n in pose)
        script.extend([f"camera {camera}", "wait 60f", f"dump before{angle}",
                       f"screenshot pan{angle}", f"dump after{angle}"])
    return [str(exe), "--profile", str(profile), "--lighting", "enhanced", "play", "--stage",
            *stage, "--headless", "--size", SETTINGS["display.size"], "--cmds", "; ".join(script + ["quit"])]


def matches(data, pose):
    # Game (+Z up) to Bevy (+Y up), allowing KJK's snapped floating origin.
    x, y, z, yaw, pitch, fov = pose
    yaw, pitch = math.radians(yaw), math.radians(pitch)
    forward = (math.cos(yaw)*math.cos(pitch), math.sin(pitch), -math.sin(yaw)*math.cos(pitch))
    return (all(math.isfinite(v) for v in data)
            and all(abs(math.remainder(a-b, step)) < 0.003
                    for a, b, step in zip(data, (x, z, -y), (72, 24, 72)))
            and all(abs(a-b) < 0.0001 for a, b in zip(data[3:6], forward))
            and abs(data[6]-fov) < 0.003)


def trace_cameras(path, cameras):
    """Require each pose to appear in order for a sustained interval."""
    require(path.is_file() and not path.is_symlink() and path.stat().st_size <= 16 << 20,
            "Нет допустимой трассы KJK_CAMERA_CSV.")
    found, held = [], 0
    with path.open(encoding="utf-8", newline="") as fp:
        rows = csv.reader(fp)
        require(next(rows, []) == "t,dt,x,y,z,fx,fy,fz,fov".split(","), "Неизвестный формат camera.csv.")
        for row in rows:
            require(len(row) == 9, "Повреждена трасса камеры.")
            data = [float(v) for v in row[2:]]
            if len(found) < len(cameras):
                held = held + 1 if matches(data, cameras[len(found)]) else 0
                if held >= 45:
                    found.append(data)
                    held = 0
    require(len(found) == len(cameras), "Камера KJK не подтвердила последовательность ракурсов.")
    return found


def snapshot(doc, scene, tier, mode):
    facts = doc.get("facts") if isinstance(doc, dict) else None
    require(isinstance(facts, dict), "В дампе отсутствует facts.")
    pipelines = facts.get("pipelines")
    require(isinstance(pipelines, dict) and type(pipelines.get("failed")) is int
            and pipelines["failed"] == 0,
            "Есть ошибки графических конвейеров или нет счётчика KJK.")
    sim, vol = facts.get("sim"), facts.get("spire_volumetrics")
    require(isinstance(sim, dict) and str(sim.get("module")).lower() == MODULES[scene]
            and type(sim.get("tick")) is int and sim["tick"] == TICKS[scene]
            and isinstance(sim.get("hash"), str) and sim["hash"].strip(),
            "Не подтверждены модуль, такт и хеш состояния.")
    require(isinstance(vol, dict) and vol.get("enabled") is (mode == "on")
            and vol.get("active") is True and vol.get("fog_grid") is False
            and vol.get("quality") == tier and vol.get("budget") == TIERS[tier],
            f"Проверь патч и Enhanced. Не подтверждён обычный проход {tier} в режиме {mode}.")
    counts = ("budget", "candidates", "selected", "visible", "nonzero", "blades")
    require(all(type(vol.get(k)) is int and vol[k] >= 0 for k in counts)
            and vol["nonzero"] <= vol["visible"] <= vol["selected"] <= min(vol["budget"], vol["candidates"])
            and vol["selected"] == (min(vol["budget"], vol["candidates"]) if mode == "off" else vol["visible"]),
            "Счётчики источников не согласуются с лимитом или режимом.")
    return sim["hash"], {k: vol[k] for k in ("enabled", "active", "fog_grid", "quality", *counts)}


def capture(work, output, scene, cameras, tier, mode, images):
    read, log = run_files(work, output)
    require(not re.search(r"look file:? mod/", log), "Обнаружен сторонний профиль освещения.")
    actual = trace_cameras(work / "camera.csv", cameras)
    shots, hashes = [], set()
    for angle, pose in zip(ANGLES, actual, strict=True):
        before, after = [snapshot(json.loads(read(f"{name}{angle}.json")), scene, tier, mode)
                         for name in ("before", "after")]
        hashes.update([before[0], after[0]])
        png = read(f"pan{angle}.png")
        check_png(png)
        key = f"{tier}-{mode}-{angle}"
        images[key] = png
        shots.append(dict(angle=angle, camera_bevy=pose, before=before[1], after=after[1],
                          png_sha256=hashlib.sha256(png).hexdigest()))
    require(len(hashes) == 1, "Состояние симуляции изменилось во время съёмки.")
    require(any(s["before"]["candidates"] for s in shots), "За весь поворот не было источников для отбора.")
    return hashes.pop(), shots


def pair(off, on):
    a, b = off["before"], on["before"]
    stable = a == off["after"] and b == on["after"]
    comparable = stable and all(a[k] == b[k] for k in ("candidates", "blades"))
    return dict(angle=off["angle"], comparable=comparable, identical=off["png_sha256"] == on["png_sha256"],
                off=a, on=b, delta=b["visible"] - a["visible"] if comparable else None,
                nonzero_delta=b["nonzero"] - a["nonzero"] if comparable else None)


def comparison(report):
    page = Path(__file__).with_name("compare.html").read_text(encoding="utf-8")
    # Only numbers, flags and names from fixed lists, no logs or paths.
    data = {k: report[k] for k in ("scene", "module", "cameras", "pairs", "tick", "lights")}
    return page.replace("/*REPORT*/null", json.dumps(data, allow_nan=False))


def main(args=None):
    cli = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    cli.add_argument("--kjk", required=True, type=Path, help="исполняемый файл KJK с патчем")
    cli.add_argument("--game", required=True, type=Path, help="каталог данных KOTOR I")
    cli.add_argument("--out", required=True, type=Path, help="новый каталог вне игры")
    cli.add_argument("--scene", choices=MODULES, default="upper",
                     help="upper — верхняя кантина, cantina — нижняя, arena — бой в Анкорхеде")
    cli.add_argument("--lights", choices=("live", "stock"), default="live",
                     help="live — включить рассчитанные лампы KJK, stock — выбор движка")
    cli.add_argument("--reference-camera", action="store_true",
                     help="использовать прежнюю камеру KJK вместо прохода кантины, на арену не влияет")
    cli.add_argument("--dry-run", action="store_true", help="проверить пути и показать команды без запуска и записи")
    a = cli.parse_args(args)
    exe, game, out, cameras = inputs(a)
    report = dict(kjk="0.26.1", scene=a.scene, module=MODULES[a.scene], cameras=cameras, tick=TICKS[a.scene],
                  camera_source="reference" if a.scene == "arena" or a.reference_camera else "passage",
                  lights=a.lights, settings=SETTINGS, overrides=OVERRIDES, runs={}, pairs={})
    plan = [(tier, mode, f"{tier}-{mode}") for tier in TIERS for mode in MODES]
    if a.dry_run:
        for tier, mode, key in plan:
            cmd = command(exe, f"<temp>/{key}/profile.toml", a.scene, cameras)
            print(f"KJK_VOLUMETRICS={tier}  {SWITCH}={mode}  lights={a.lights}  KJK_LEGACY_BLEND_MERGE=0", json.dumps(cmd, ensure_ascii=False))
        return
    images, states = {}, set()
    report["binary_sha256"] = digest(exe)
    with tempfile.TemporaryDirectory(prefix="vol-") as temp:
        root = Path(temp).resolve()
        require(not root.is_relative_to(game), "Временный каталог внутри игры.")
        version = run([str(exe), "--version"], root / "version", game)
        require(re.search(r"\bv?0\.26\.1\b", version), "Требуется KJK 0.26.1.")
        for n, (tier, mode, key) in enumerate(plan, 1):
            print(f"{n}/{len(plan)}  {key}", flush=True)
            work = root / key
            cmd = command(exe, work / "profile.toml", a.scene, cameras)
            result = run(cmd, work, game, tier, mode, a.lights)
            state, shots = capture(work, result, a.scene, cameras, tier, mode, images)
            states.add(state)
            require(len(states) == 1, "Состояние симуляции различается между запусками.")
            report["runs"][key] = shots
        require(report["binary_sha256"] == digest(exe), "Во время проверки изменился движок.")
    report["sim_hash"] = states.pop()
    for tier in TIERS:
        off, on = [report["runs"][tier + "-" + m] for m in MODES]
        pairs = [pair(x, y) for x, y in zip(off, on, strict=True)]
        report["pairs"][tier] = pairs
        changes = [p["delta"] for p in pairs if p["comparable"]]
        print(f"{tier}  Сопоставимых пар {len(changes)}/{len(pairs)}. Изменения числа видимых сфер {changes}.")
        if not any(max(p["off"]["nonzero"], p["on"]["nonzero"]) for p in pairs):
            print("Нет видимых сфер с ненулевым цветом. Эффект на этой сцене не подтверждён.")
        if not any(p["off"]["candidates"] > TIERS[tier] for p in pairs):
            print("Лимит нигде не превышен. Вытеснение ламп здесь не проверено.")
        if a.scene == "arena" and not any(min(p["off"]["blades"], p["on"]["blades"]) >= 2 for p in pairs):
            print("Сцена с несколькими активными клинками не подтверждена.")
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
