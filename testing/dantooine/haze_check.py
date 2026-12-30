#!/usr/bin/env python3
"""Сравнение Dantooine Haze 0.4.0 в обычном KJK 0.26.1. Python 3.11+."""
import argparse
import hashlib
import io
import json
from pathlib import Path
import re
import stat
import subprocess
import sys
import tempfile
import tomllib
import zipfile
import zlib

import dantooine_check as scene
from dantooine_check import require

MOD = "spire-light-dantooine-haze"
LOOK = "looks/danm14aa.toml"
HAZE = dict(start=32.0, source=78.0, source_fade=52.0, density=0.004,
            most=0.16, dim=0.90, gain=0.80, history=0.72)
LAYER = f'[[layers]]\nkind = "mod_folder"\nname = "{MOD}"\npath = "../mod"\n'


def read_mod(path):
    require(path.is_file() and path.stat().st_size <= 1 << 20, "Ожидается ZIP до 1 МиБ.")
    raw = path.read_bytes()
    with zipfile.ZipFile(io.BytesIO(raw)) as archive:
        infos = archive.infolist()
        require(len(infos) == 3 and {i.filename for i in infos} == {"mod.toml", "README.md", LOOK},
                "Нужны только mod.toml, README.md и looks/danm14aa.toml без дубликатов.")
        files = {}
        for i in infos:
            require(i.filename == i.orig_filename and stat.S_IFMT(i.external_attr >> 16) in (0, stat.S_IFREG)
                    and i.compress_type in (zipfile.ZIP_STORED, zipfile.ZIP_DEFLATED)
                    and not i.flag_bits & 1 and i.file_size <= 256 << 10, "Недопустимый элемент ZIP.")
            files[i.filename] = archive.read(i)
    manifest = tomllib.loads(files["mod.toml"].decode())
    mod = manifest.get("mod")
    require(set(manifest) == {"mod", "capabilities"} and manifest["capabilities"] == {"assets": True}
            and isinstance(mod, dict) and isinstance(mod.get("description"), str)
            and mod == dict(id=MOD, game="k1", tier=1, name="Spire Light - Dantooine Haze",
                            version="0.4.0", engine_api="0.4", redistributable=False,
                            repository="https://github.com/DevilfrostNad/Spire-Light",
                            description=mod["description"]), "Неверный манифест Dantooine Haze 0.4.0.")
    require(tomllib.loads(files[LOOK].decode()) == {"sky_haze": HAZE}, "Изменены настройки Haze.")
    # README is never installed or opened by KJK.
    del files["README.md"]
    return files, hashlib.sha256(raw).hexdigest()


def capture(work, trace, enabled):
    read, log = scene.run_files(work, trace)
    looks = set(re.findall(r"look file: (mod/\S+)", log))
    require("look file mod/" not in log and looks == ({f"mod/{MOD}/{LOOK}"} if enabled else set()),
            "Не подтверждён ожидаемый набор файлов освещения.")
    haze = re.findall(r"sky haze: SkyHazeLook \{ ([^}\r\n]+) \}", log)
    require(bool(haze) == enabled and ("sky haze:" in log) == enabled,
            "Сообщение sky haze не соответствует режиму.")
    for row in haze:
        actual = dict(item.split(": ", 1) for item in row.split(", "))
        require(all(float(actual.get(k, "nan")) == v for k, v in HAZE.items()),
                "Параметры sky haze в журнале отличаются от Haze 0.4.0.")
    hashes = []
    for name in ("before.json", "after.json"):
        doc = json.loads(read(name))
        facts = doc.get("facts") if isinstance(doc, dict) else None
        sim = facts.get("sim") if isinstance(facts, dict) else None
        require(isinstance(sim, dict) and str(sim.get("module")).lower() == scene.MODULE
                and type(sim.get("tick")) is int and sim["tick"] == scene.TICK
                and isinstance(sim.get("hash"), str) and sim["hash"].strip(),
                f"В {name} не подтверждены модуль, такт и хеш.")
        hashes.append(sim["hash"])
    require(hashes[0] == hashes[1], "Симуляция изменилась во время съёмки.")
    png = read("dantooine.png")
    scene.check_png(png)
    return hashes[0], png


def main(args=None):
    cli = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    for name in ("kjk", "game", "mod", "out"):
        cli.add_argument("--" + name, type=Path, required=True)
    cli.add_argument("--dry-run", action="store_true", help="проверить входные файлы без запуска и записи")
    a = cli.parse_args(args)
    exe, game, out = scene.inputs(a)
    files, checksum = read_mod(a.mod.expanduser())
    if a.dry_run:
        for mode in ("off", "on"):
            print(mode, MOD if mode == "on" else "install",
                  json.dumps(scene.command(exe, f"<temp>/{mode}/profile.toml", 0)))
        return
    images, states = {}, {}
    binary = scene.digest(exe)
    with tempfile.TemporaryDirectory(prefix="haze-") as temp:
        root = Path(temp).resolve()
        require(not root.is_relative_to(game), "Временный каталог внутри игры.")
        version = scene.run([str(exe), "--version"], root / "version", game)
        require(re.search(r"\bv?0\.26\.1\b", version), "Требуется KJK 0.26.1.")
        (root / "mod" / "looks").mkdir(parents=True)
        for name, blob in files.items():
            (root / "mod" / name).write_bytes(blob)
        for mode in ("off", "on"):
            print("Haze", mode, flush=True)
            work = root / mode
            cmd = scene.command(exe, work / "profile.toml", 0)
            profile = scene.PROFILE + (LAYER if mode == "on" else "")
            trace = scene.run(cmd, work, game, profile=profile)
            states[mode], images[mode] = capture(work, trace, mode == "on")
        require(states["off"] == states["on"], "Состояние симуляции различается между запусками.")
        require(binary == scene.digest(exe), "Во время проверки изменился движок.")
    report = dict(module=scene.MODULE, kjk="0.26.1", binary_sha256=binary, settings=scene.SETTINGS,
                  camera=scene.CAMERA, tick=scene.TICK, animation_seconds=3, sim_hash=states["off"],
                  mod=MOD, zip_sha256=checksum, sky_haze=HAZE,
                  png_sha256={k: hashlib.sha256(v).hexdigest() for k, v in images.items()})
    page = Path(__file__).with_name("compare-haze.html").read_bytes()
    out.mkdir()
    for mode, blob in images.items():
        (out / f"haze-{mode}.png").write_bytes(blob)
    (out / "report.json").write_text(json.dumps(report, indent=2) + "\n", encoding="utf-8")
    (out / "index.html").write_bytes(page)
    if images["off"] == images["on"]:
        print("PNG совпали побайтно. Видимое действие Haze не подтверждено.")


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, RuntimeError, subprocess.SubprocessError, zipfile.BadZipFile, zlib.error) as exc:
        sys.exit(f"Проверка прервана. {exc}")
