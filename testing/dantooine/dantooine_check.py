#!/usr/bin/env python3
"""Сравнение травы на Дантуине в KJK 0.26.1 с патчем Spire Light. Python 3.11+."""
import argparse
import hashlib
import json
import math
import os
from statistics import median
from pathlib import Path
import re
import struct
import subprocess
import sys
import tempfile
import zlib

MODULE = "danm14aa"
SWITCH = "KJK_SPIRE_GRASS"
RANGES = {"off": 30, "lite": 45, "full": 60}
CAMERA = "163.2 139.3 2.4 90 -5 40"
TICK = 375
WARMUP = 5
SETTINGS = {
    "display.grass": "true",
    "display.mode": "window", "display.size": "1280x720", "display.vsync": "false",
    "display.revision": "1", "display.lighting": "enhanced", "display.pbr": "true",
    "display.msaa": "taa", "display.shadows": "high", "display.ssr": "half",
    "display.volumetrics": "high", "display.ambient_occlusion": "high",
    "display.rt_direct": "off", "display.rt_gi": "false", "display.rt_reflections": "false",
    "display.frame_gen": "off", "game.autosave": "false", "feedback.tutorials": "false",
}
PROFILE = '''schema_version = 1
name = "Dantooine Test"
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


def command(exe, profile, seconds):
    # Hold the simulation and the separate grass animation clock for the image.
    script = (f"wait world; tick {TICK}; camera {CAMERA}; anim 3; wait 1500ms; wait 90f; "
              "dump before; screenshot dantooine; dump after; ")
    if seconds:
        script += (f"anim run; tick run; wait {WARMUP}s; dump start; "
                   f"wait {seconds}s; dump end; ")
    return [str(exe), "--profile", str(profile), "--lighting", "enhanced", "play",
            "--stage", MODULE, "--headless", "--size", SETTINGS["display.size"],
            "--cmds", script + "quit"]


def run(cmd, work, game, mode="off", *, profile=PROFILE):
    work.mkdir()
    for name in ("home", "store", "saves"):
        (work / name).mkdir()
    (work / "profile.toml").write_text(profile, encoding="utf-8")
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


def snapshot(doc, mode, frozen):
    facts = doc.get("facts") if isinstance(doc, dict) else None
    require(isinstance(facts, dict), "В дампе отсутствует facts.")
    sim, grass = facts.get("sim"), facts.get("grass")
    require(isinstance(sim, dict) and str(sim.get("module")).lower() == MODULE
            and type(sim.get("tick")) is int, "Не подтверждена сцена danm14aa.")
    if frozen:
        require(sim["tick"] == TICK and isinstance(sim.get("hash"), str) and sim["hash"],
                "Движок не подтвердил остановку симуляции на нужном такте.")
    require(isinstance(grass, dict) and grass.get("spire_mode") == mode
            and grass.get("spire_far_m") == RANGES[mode],
            f"Проверь патч. Не подтверждены {SWITCH}={mode} и дальность {RANGES[mode]} м.")
    require(grass.get("missing_texture") is False
            and isinstance(grass.get("texture"), str) and grass["texture"].strip()
            and isinstance(grass.get("size"), list) and len(grass["size"]) == 2
            and all(type(n) is int and n > 0 for n in grass["size"]),
            "KJK не подтвердил загрузку текстуры травы.")
    require(all(type(grass.get(k)) is int for k in ("entities", "shown", "in_range", "tufts"))
            and grass["tufts"] > 0 and 0 < grass["in_range"] <= grass["shown"] <= grass["entities"],
            "В зоне камеры нет активных участков травы.")
    bands = grass.get("spire_bands")
    last = tuple(RANGES).index(mode)
    require(isinstance(bands, list) and len(bands) == 3
            and all(type(n) is int and n >= 0 for n in bands) and sum(bands) == grass["tufts"]
            and bands[last] > 0 and not any(bands[last+1:])
            and isinstance(grass.get("spire_fog"), bool),
            "Состав групп травы или значение spire_fog не соответствует режиму.")
    return {k: grass[k] for k in ("texture", "size", "tufts", "entities", "shown", "in_range",
                                  "spire_mode", "spire_far_m", "spire_bands", "spire_fog")}


def timing(start, end, seconds):
    # Like kjk bench: wall time and rendered frames between two console dumps.
    if not all(type(doc.get(k)) is int and doc[k] >= 0
               for doc in (start, end) for k in ("frame", "elapsed_ms")):
        return None
    frames = end["frame"] - start["frame"]
    ms = end["elapsed_ms"] - start["elapsed_ms"]
    if frames < 2 or ms < 1000 * seconds or end["facts"]["sim"]["tick"] <= start["facts"]["sim"]["tick"]:
        return None
    result = {"frames": frames, "elapsed_ms": ms, "mean_ms": ms / frames}
    # KJK keeps at most the last 4000 samples. Only include percentiles that
    # cover the entire window. The mean above uses every frame regardless.
    vitals = end["facts"].get("vitals")
    if isinstance(vitals, dict) and vitals.get("frames") == frames:
        dist = vitals.get("frame_ms")
        if (isinstance(dist, dict) and all(type(dist.get(k)) in (int, float)
                and math.isfinite(dist[k]) and dist[k] > 0 for k in ("p50", "p95"))
                and dist["p50"] <= dist["p95"]):
            result.update(p50_ms=dist["p50"], p95_ms=dist["p95"])
    return result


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


def capture(work, output, mode, seconds):
    read, log = run_files(work, output)
    require(not re.search(r"look file:? mod/", log), "Обнаружен сторонний профиль освещения.")
    before, after = [json.loads(read(name + ".json")) for name in ("before", "after")]
    grass = snapshot(before, mode, True)
    sim_hash = before["facts"]["sim"]["hash"]
    require(grass == snapshot(after, mode, True) and sim_hash == after["facts"]["sim"]["hash"],
            "Во время съёмки изменилось состояние симуляции или участков травы.")
    png = read("dantooine.png")
    check_png(png)
    result = {"mode": mode, "grass": grass, "sim_hash": sim_hash,
              "png_sha256": hashlib.sha256(png).hexdigest(), "timing": None}
    if seconds:
        start, end = [json.loads(read(name + ".json")) for name in ("start", "end")]
        for doc in (start, end):
            active = snapshot(doc, mode, False)
            require(all(active[key] == grass[key] for key in ("texture", "tufts", "spire_bands", "spire_fog")),
                    "В измерительном интервале изменились данные травы.")
        result["timing"] = timing(start, end, seconds)
    return result, png


def summary(runs):
    if any(item["timing"] is None for item in runs):
        return None
    means = {mode: median(item["timing"]["mean_ms"] for item in runs if item["mode"] == mode)
             for mode in RANGES}
    return {mode: {"mean_ms": ms, "delta_ms": ms - means["off"],
                   "delta_pct": 100 * (ms / means["off"] - 1)} for mode, ms in means.items()}


def comparison(report):
    template = Path(__file__).with_name("compare.html").read_text(encoding="utf-8")
    fields = {}
    for item in report["runs"][:3]:
        mode = item["mode"]
        fields[mode] = {"bands": item["grass"]["spire_bands"], "in_range": item["grass"]["in_range"]}
        if report["summary"]:
            fields[mode].update(report["summary"][mode])
    # Numeric values only. Embed the table locally so file:// works offline.
    return template.replace("/*REPORT*/null", json.dumps(fields, allow_nan=False))


def inputs(a):
    exe, game, out = (p.expanduser().resolve() for p in (a.kjk, a.game, a.out))
    require(exe.is_file() and os.access(exe, os.X_OK) and exe.name.lower() in ("kjk", "kjk.exe"),
            "Укажи доверенный файл kjk или kjk.exe.")
    require(game.is_dir() and {"chitin.key", "dialog.tlk"} <=
            {p.name.lower() for p in game.iterdir() if p.is_file()}, "Не найден каталог данных KOTOR I.")
    require(any(p.name.lower() == "modules" and p.is_dir()
                and any(f.name.lower() == MODULE + ".rim" and f.is_file() for f in p.iterdir())
                for p in game.iterdir()), "Не найден modules/danm14aa.rim.")
    require(out.parent.is_dir() and not out.exists() and not a.out.expanduser().is_symlink()
            and not out.is_relative_to(game), "Нужен новый каталог вне игры с существующим родителем.")
    return exe, game, out


def main(args=None):
    cli = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    cli.add_argument("--kjk", required=True, type=Path, help="исполняемый файл KJK с патчем")
    cli.add_argument("--game", required=True, type=Path, help="каталог данных KOTOR I")
    cli.add_argument("--out", required=True, type=Path, help="новый каталог вне игры")
    cli.add_argument("--seconds", type=int, default=6, help="длительность замера от 2 до 30 с, 0 для одних снимков")
    cli.add_argument("--rounds", type=int, default=1, choices=(1, 3), help="число серий, по умолчанию одна")
    cli.add_argument("--dry-run", action="store_true", help="показать команды без запуска и записи")
    a = cli.parse_args(args)
    exe, game, out = inputs(a)
    require(a.seconds == 0 or 2 <= a.seconds <= 30, "Укажи 0 либо от 2 до 30 секунд.")
    modes = list(RANGES)
    order = [modes[i:] + modes[:i] for i in range(a.rounds)]
    if a.dry_run:
        for batch in order:
            for mode in batch:
                print(f"{SWITCH}={mode}", json.dumps(command(exe, "<temp>/profile.toml", a.seconds),
                                                      ensure_ascii=False))
        return
    records, images = [], {}
    with tempfile.TemporaryDirectory(prefix="dantooine-") as temp:
        root = Path(temp).resolve()
        require(not root.is_relative_to(game), "Временный каталог внутри игры.")
        binary = digest(exe)
        version = run([str(exe), "--version"], root / "version", game)
        require(re.search(r"\bv?0\.26\.1\b", version), "Требуется KJK 0.26.1.")
        for number, batch in enumerate(order, 1):
            for mode in batch:
                print(f"Серия {number} из {a.rounds}, {SWITCH}={mode}", flush=True)
                work = root / f"{number}-{mode}"
                cmd = command(exe, work / "profile.toml", a.seconds)
                output = run(cmd, work, game, mode)
                item, png = capture(work, output, mode, a.seconds)
                if records:
                    first = records[0]
                    require(first["sim_hash"] == item["sim_hash"] and
                            all(first["grass"][key] == item["grass"][key] for key in
                                ("texture", "size", "tufts", "spire_fog")),
                            "Состояние симуляции или исходная трава различаются между запусками.")
                records.append(dict(item, round=number))
                images.setdefault(mode, png)
        require(binary == digest(exe), "Во время проверки изменился движок.")
    report = dict(module=MODULE, kjk="0.26.1", binary_sha256=binary, settings=SETTINGS,
                  camera=CAMERA, tick=TICK, animation_seconds=3, rounds=a.rounds,
                  warmup_seconds=WARMUP if a.seconds else 0, window_seconds=a.seconds,
                  runs=records, summary=summary(records))
    page = comparison(report)
    out.mkdir()
    for mode, blob in images.items():
        (out / f"dantooine-{mode}.png").write_bytes(blob)
    (out / "report.json").write_text(json.dumps(report, indent=2, allow_nan=False) + "\n", encoding="utf-8")
    (out / "compare.html").write_text(page, encoding="utf-8")
    if len(set(images.values())) < 3:
        print("Некоторые PNG совпали побайтно. Проверь видимые изменения вручную.")
    if report["summary"]:
        for mode, stats in report["summary"].items():
            print(f"{mode:4}  {stats['mean_ms']:.3f} мс/кадр  {stats['delta_pct']:+.1f}% к off")
    elif a.seconds:
        print("Не все интервалы подтверждены движком. Снимки сохранены без общего сравнения времени.")


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, RuntimeError, subprocess.SubprocessError) as exc:
        sys.exit(f"Проверка прервана. {exc}")
