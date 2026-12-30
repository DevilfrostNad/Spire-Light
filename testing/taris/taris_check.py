#!/usr/bin/env python3
"""Кантина Тариса. Сравнение KJK 0.26.1 с отключёнными и включёнными пробами головы."""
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

MODULE = "tar_m03ae"
SWITCH = "KJK_SPIRE_HEAD_PROBES"
SETTINGS = {
    "display.mode": "window", "display.size": "1280x720", "display.vsync": "false",
    "display.revision": "1", "display.lighting": "enhanced", "display.pbr": "true",
    "display.msaa": "taa", "display.shadows": "high", "display.ssr": "half",
    "display.volumetrics": "high", "display.ambient_occlusion": "high",
    "display.rt_direct": "off", "display.rt_gi": "false", "display.rt_reflections": "false",
    "display.frame_gen": "off", "game.autosave": "false", "feedback.tutorials": "false",
}
PROFILE = '''schema_version = 1
name = "Taris Test"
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


def check_bake(folder):
    require(folder.is_dir(), "Укажи папку запечённого освещения одной локации.")
    names = {p.name for p in folder.iterdir()
             if p.is_file() and not p.is_symlink() and p.stat().st_size}
    probes = {"probes-hybrid.bin", "probes-hybrid.txt"} & names
    require(probes and "fingerprint.txt" in names and any(n.endswith(".klm") or
            (n.endswith(".png") and not n.endswith(".dir.png")) for n in names),
            "Нужны fingerprint.txt, карты света и probes-hybrid.bin или probes-hybrid.txt.")
    return {n: digest(folder / n) for n in sorted(probes | {"fingerprint.txt"})}


def command(exe, profile, bake, talk, tick):
    cmd = [str(exe), "--profile", str(profile), "--lighting", "enhanced"]
    if bake:
        cmd += ["--bake", str(bake)]
    cmd += ["play", "--stage", MODULE, "--headless", "--size", SETTINGS["display.size"]]
    if talk:
        cmd += ["--talk", talk]
    script = (f"wait world; tick {tick}; wait 1500ms; wait 90f; "
              "dump before; screenshot cantina; dump after; quit")
    return cmd + ["--cmds", script]


def run(cmd, work, game, mode="off"):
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


def snapshot(doc, mode, baked, talk, tick):
    facts = doc.get("facts") if isinstance(doc, dict) else None
    require(isinstance(facts, dict), "В дампе отсутствует facts.")
    sim, probes = facts.get("sim"), facts.get("light_probes")
    require(isinstance(sim, dict) and str(sim.get("module")).lower() == MODULE
            and sim.get("tick") == tick and isinstance(sim.get("hash"), str) and sim["hash"],
            "Не подтверждены модуль tar_m03ae и остановка на нужном такте.")
    require(isinstance(probes, dict) and probes.get("on") is True
            and all(type(probes.get(k)) is int and probes[k] > 0
                    for k in ("probes", "with_light", "objects_probed")),
            "Нет активных световых проб для объектов сцены.")
    enabled = mode == "on"
    require(probes.get("spire_enabled") is enabled,
            f"Проверь патч и поддержку {SWITCH}={mode}.")
    require(probes.get("spire_hybrid") is baked,
            "Статус гибридных проб не совпал с запросом. Проверь --bake и файлы игры.")
    line = facts.get("dialogue")
    if talk:
        require(isinstance(line, dict) and isinstance(line.get("dialog"), str)
                and line["dialog"] and type(line.get("entry")) is int,
                "Реплика диалога не подтверждена. Проверь тег или выбери другой --tick.")
        line = {"dialog": line["dialog"], "entry": line["entry"]}
    else:
        require(line is None, "В обзорном кадре начался разговор. Выбери другой --tick.")
    heads = probes.get("spire_heads")
    expected = (1, 2) if talk and enabled else (0,)
    require(type(heads) is int and heads in expected,
            f"Неожиданное число активных голов ({heads}). Проверь ракурс, персонажа и --tick.")
    return {"tick": tick, "sim_hash": sim["hash"], "dialogue": line,
            "light_probes": {k: probes[k] for k in ("probes", "with_light", "objects_probed",
                                                    "spire_enabled", "spire_hybrid", "spire_heads")}}


def capture(work, output, mode, baked, talk, tick):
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
    require(not re.search(r"look file:? mod/", log), "Обнаружен сторонний профиль освещения.")
    states = [snapshot(json.loads(read(name)), mode, baked, talk, tick)
              for name in ("before.json", "after.json")]
    require(states[0] == states[1], "Пока делался снимок, состояние сцены изменилось.")
    png = read("cantina.png")
    check_png(png)
    return states[0], png


def main(args=None):
    cli = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    cli.add_argument("--kjk", required=True, type=Path, help="исполняемый файл KJK с патчем")
    cli.add_argument("--game", required=True, type=Path, help="каталог данных KOTOR I")
    cli.add_argument("--out", type=Path, help="новый каталог вне игры")
    cli.add_argument("--bake", type=Path, help="папка освещения кантины, обязательна для диалога")
    cli.add_argument("--talk", help="тег персонажа из кантины")
    cli.add_argument("--tick", type=int, default=250, help="такт симуляции, по умолчанию 250")
    cli.add_argument("--list-actors", action="store_true", help="только показать теги персонажей")
    cli.add_argument("--dry-run", action="store_true", help="вывести команды без запуска и записи")
    a = cli.parse_args(args)
    exe, game = (p.expanduser().resolve() for p in (a.kjk, a.game))
    require(exe.is_file() and os.access(exe, os.X_OK) and exe.name.lower() in ("kjk", "kjk.exe"),
            "Укажи доверенный файл kjk или kjk.exe.")
    require(game.is_dir() and {"chitin.key", "dialog.tlk"} <=
            {p.name.lower() for p in game.iterdir() if p.is_file()}, "Не найден каталог данных KOTOR I.")
    require(any(p.name.lower() == "modules" and p.is_dir()
                and any(f.name.lower() == MODULE + ".rim" and f.is_file() for f in p.iterdir())
                for p in game.iterdir()), "Не найден modules/tar_m03ae.rim.")
    require(1 <= a.tick <= 10000, "Допустимые такты от 1 до 10000.")
    lookup = [str(exe), "mod", "find", "characters", "--game", "k1", "--module", MODULE]
    if a.list_actors:
        require(not (a.talk or a.out or a.bake), "Для --list-actors нужны только --kjk и --game.")
        if a.dry_run:
            print(json.dumps(lookup, ensure_ascii=False))
            return
    else:
        require(a.out is not None, "Для съёмки требуется --out.")
        require(a.talk is None or (re.fullmatch(r"[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,63}", a.talk)
                                  and a.bake), "Для --talk нужны тег персонажа и --bake.")
        bake = a.bake.expanduser().resolve() if a.bake else None
        bake_hashes = check_bake(bake) if bake else {}
        out = a.out.expanduser().resolve()
        require(out.parent.is_dir() and not out.exists() and not a.out.expanduser().is_symlink()
                and not out.is_relative_to(game) and not (bake and out.is_relative_to(bake)),
                "Нужен новый каталог вне игры и папки освещения с существующим родителем.")
        if a.dry_run:
            for mode in ("off", "on"):
                print(f"{SWITCH}={mode}", json.dumps(command(exe, "<temp>/profile.toml", bake,
                                                            a.talk, a.tick), ensure_ascii=False))
            return
    with tempfile.TemporaryDirectory(prefix="taris-") as temp:
        root = Path(temp).resolve()
        require(not root.is_relative_to(game), "Временный каталог внутри игры.")
        version = run([str(exe), "--version"], root / "version", game)
        require(re.search(r"\bv?0\.26\.1\b", version), "Требуется KJK 0.26.1.")
        if a.list_actors:
            print(run(lookup, root / "actors", game).strip())
            return
        binary = digest(exe)
        states, frames = {}, {}
        for mode in ("off", "on"):
            work = root / mode
            print(f"{SWITCH}={mode}", flush=True)
            cmd = command(exe, work / "profile.toml", bake, a.talk, a.tick)
            output = run(cmd, work, game, mode)
            states[mode], frames[mode] = capture(work, output, mode, bool(bake), a.talk, a.tick)
        require(binary == digest(exe) and (not bake or check_bake(bake) == bake_hashes),
                "Во время проверки изменился движок или файлы проб.")
    require(all(states["off"][k] == states["on"][k] for k in ("sim_hash", "dialogue")),
            "Кадры относятся к разным состояниям симуляции или репликам.")
    require(all(states["off"]["light_probes"][k] == states["on"]["light_probes"][k]
                for k in ("probes", "with_light")), "Различается набор световых проб.")
    identical = frames["off"] == frames["on"]
    report = dict(module=MODULE, kjk="0.26.1", binary_sha256=binary, settings=SETTINGS,
                  bake_sha256=bake_hashes, talk=a.talk, tick=a.tick, captures=states,
                  png_bytes_identical=identical, png_sha256={
                      key: hashlib.sha256(blob).hexdigest() for key, blob in frames.items()})
    comparison = Path(__file__).with_name("compare.html").read_bytes()
    out.mkdir()
    (out / "compare.html").write_bytes(comparison)
    for mode, blob in frames.items():
        (out / f"cantina-{mode}.png").write_bytes(blob)
    (out / "report.json").write_text(json.dumps(report, indent=2) + "\n", encoding="utf-8")
    if not a.talk:
        print("Контрольный кадр без диалога. В обоих случаях spire_heads = 0.")
    elif identical:
        print("Сработал расчёт для головы, но PNG совпали побайтно. Видимых изменений не подтверждено.")
    else:
        print("Диалог подтверждён. Вручную сравни свет на лице, шее и фоне.")


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, RuntimeError, subprocess.SubprocessError) as exc:
        sys.exit(f"Проверка прервана. {exc}")
