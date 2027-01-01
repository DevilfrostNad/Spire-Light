#!/usr/bin/env python3
"""Парные кадры моделей Spire Light 0.8.0 на «Эндар Спайр». KJK 0.26.1, Python 3.11+."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import stat
import shutil
import struct
import subprocess
import sys
import tempfile
import zlib

MODULE = "end_m01aa"
SUBJECTS = {
    "player": ("pmbbm", "pmha01"),
    "trask": ("n_repsold", "n_traskh"),
    "carth": ("p_carthbb", "p_carthh"),
    "bastila": ("p_bastilabb", "p_bastilah"),
    "canderous": ("p_candbb", "p_candh"),
    "jolee": ("p_joleebb", "p_joleeh"),
    "juhani": ("p_juhanibb", "p_juhanih"),
    "mission": ("p_missionbb", "p_missionh"),
}
TICKS = (375, 1000, 2000)
MODES = ("off", "on")
SWITCH = "KJK_SPIRE_MODELS"
PORTRAITS = "KJK_SPIRE_PORTRAITS"
FACIAL_SETTINGS = b"# Spire Light\n[speech]\ncoarticulation = true\n\n[eyelids]\ngain = 1.08\nmax_turn = 30.0\n"
# Only the launcher's exact presets are safe to load, never arbitrary TOML.
FACIAL_PRESETS = {hashlib.sha256(data).hexdigest(): data for data in (
    FACIAL_SETTINGS,
    b"# Spire Light\n[speech]\ncoarticulation = true\n",
    b"# Spire Light\n[eyelids]\ngain = 1.08\nmax_turn = 30.0\n",
)}
PROFILE_HEADS = ("n_traskh", "p_carthh", "p_bastilah")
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
name = "Spire Characters Test"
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

PACK_LAYER = """[[layers]]
kind = "mod_folder"
name = "spire_characters"
path = "assets"
enabled = true
"""


def require(ok, message):
    if not ok:
        raise ValueError(message)


def digest(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def ordinary(path, *, folder=False):
    st = path.lstat()
    right_type = stat.S_ISDIR(st.st_mode) if folder else stat.S_ISREG(st.st_mode)
    require(right_type and not (getattr(st, "st_file_attributes", 0) & stat.FILE_ATTRIBUTE_REPARSE_POINT),
            f"Нужен обычный файл или каталог без ссылки. {path.name}")
    return st.st_size


def resource_path(name):
    return Path(name) if name.startswith("models/") else Path("Override") / name


def portrait_mode(files):
    # Keep lighting and the engine switch constant across both runs.
    return "on" if any(name.endswith("_slp.tga") for name in files) else "off"


def verify_files(root, files):
    ordinary(root / "Override", folder=True)
    actual = {p.name for p in (root / "Override").iterdir()}
    if "models" in {p.name for p in root.iterdir()}:
        ordinary(root / "models", folder=True)
        actual.update("models/" + p.name for p in (root / "models").iterdir())
    require(actual == set(files), "Состав ресурсов не совпадает с манифестом.")
    for name, row in files.items():
        path = root / resource_path(name)
        size = ordinary(path)
        if name.startswith("models/"):
            settings = FACIAL_PRESETS.get(row["sha256"])
            require(settings is not None and size == len(settings) and path.read_bytes() == settings,
                    f"Неверный профиль мимики {name}.")
        else:
            require(size > 0 and digest(path) == row["sha256"],
                    f"Неверная контрольная сумма или пустой файл {name}.")


def manifest(pack):
    ordinary(pack, folder=True)
    path = pack / "spire-manifest.json"
    require(ordinary(path) <= 16 << 20, "Слишком большой манифест.")
    raw = path.read_bytes()
    doc = json.loads(raw)
    require(isinstance(doc, dict) and type(doc.get("schema")) is int and doc["schema"] == 1
            and isinstance(doc.get("files"), list) and doc["files"],
            "Нужен непустой манифест Spire Light версии 1.")
    files = {}
    profiles = set()
    profile_hash = None
    for entry in doc["files"]:
        require(isinstance(entry, dict) and all(isinstance(entry.get(k), str) and entry[k]
                                               for k in ("name", "sha256", "source")),
                "В манифесте не хватает полей файла.")
        name = entry["name"]
        if entry.get("generated") is True:
            checksum = entry["sha256"]
            require(name in {f"models/{stem}.toml" for stem in PROFILE_HEADS}
                    and checksum in FACIAL_PRESETS and profile_hash in (None, checksum),
                    f"Неверный профиль мимики {name}.")
            if "size" in entry:
                require(type(entry["size"]) is int and entry["size"] == len(FACIAL_PRESETS[checksum]),
                        f"Неверный размер профиля {name}.")
            profiles.add(name)
            profile_hash = checksum
        else:
            require(re.fullmatch(r"[a-z0-9_]+[.](?:mdl|mdx|tga|tpc|txi)", name),
                    f"Недопустимый ресурс {name}.")
        require(name not in files and re.fullmatch(r"[0-9a-f]{64}", entry["sha256"]),
                f"Недопустимый ресурс, повтор или неверный SHA-256 в манифесте. {name}")
        files[name] = {k: entry[k] for k in ("source", "sha256")}
    if profiles:
        require(profiles == {f"models/{stem}.toml" for stem in PROFILE_HEADS if stem + ".mdl" in files},
                "Неверный состав профилей мимики.")
    for name, row in files.items():
        stem, ext = name.rsplit(".", 1)
        if stem.endswith("_slp"):
            base = stem.removesuffix("_slp")
            require(ext == "tga" and re.fullmatch(
                r"n_traskh|p_carthh01|p_bastilah04|p[fm]h[abc]0[1-5](?:d[1-3]?)?", base),
                f"Неподдерживаемая маска {name}.")
            require(any(files.get(base + e, {}).get("source") == row["source"] for e in (".tga", ".tpc"))
                    and not any(base + "_rm" + e in files for e in (".tga", ".tpc")),
                    f"Для маски {name} нужна базовая текстура того же автора без _rm.")
        if ext == "toml":
            model = stem.removeprefix("models/") + ".mdl"
            require(model in files and files[model]["source"] == row["source"],
                    f"Для профиля {name} нужна модель из того же источника.")
        if ext in ("mdl", "mdx"):
            other = stem + (".mdx" if ext == "mdl" else ".mdl")
            require(other in files and files[other]["source"] == row["source"],
                    f"Отсутствует пара MDL/MDX одного автора для {name}.")
        if ext == "tga":
            require(stem + ".tpc" not in files, f"Две текстуры с именем {stem}.")
    verify_files(pack, files)
    return hashlib.sha256(raw).hexdigest(), files


def run(cmd, work, game, mode, pack, files):
    work.mkdir()
    for name in ("home", "store", "saves"):
        (work / name).mkdir()
    profile = PROFILE
    if mode == "on":
        # Load only the declared visual resources, never arbitrary mod scripts.
        target = work / "assets"
        for name in files:
            rel = resource_path(name)
            (target / rel).parent.mkdir(parents=True, exist_ok=True)
            shutil.copyfile(pack / rel, target / rel)
        verify_files(target, files)
        profile += PACK_LAYER
    (work / "profile.toml").write_text(profile, encoding="utf-8")
    (work / "settings.json").write_text(json.dumps(SETTINGS), encoding="utf-8")
    env = {k: v for k, v in os.environ.items() if not k.upper().startswith("KJK_")}
    env.update(KJK_KOTOR1=str(game), KJK_HOME=str(work / "home"), KJK_STORE=str(work / "store"),
               KJK_SETTINGS=str(work / "settings.json"), KJK_SAVES=str(work / "saves"),
               KJK_MUTE="1", KJK_MOVIES="0", KJK_UNCAPPED="1", RUST_LOG="info")
    env[SWITCH] = "off"
    env[PORTRAITS] = portrait_mode(files)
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


def command(exe, profile, subject):
    body, head = SUBJECTS[subject]
    script = ["wait world"]
    for tick in TICKS:
        script.extend([f"tick {tick}", f"anim {tick / 125:g}", "wait 1500ms", "wait 60f",
                       f"dump before{tick}", f"screenshot shot{tick}", f"dump after{tick}"])
    return [str(exe), "--profile", str(profile), "--lighting", "enhanced", "play",
            "--stage", MODULE, "--body", body, "--head", head, "--headless",
            "--size", SETTINGS["display.size"], "--cmds", "; ".join(script + ["quit"])]


def state(data, tick):
    doc = json.loads(data)
    facts = doc.get("facts") if isinstance(doc, dict) else None
    sim = facts.get("sim") if isinstance(facts, dict) else None
    require(isinstance(sim, dict) and str(sim.get("module")).lower() == MODULE
            and sim.get("tick") == tick and isinstance(sim.get("hash"), str) and sim["hash"].strip(),
            f"Дамп KJK не подтверждает модуль и состояние на такте {tick}.")
    # KJK game/src/light_probes.rs::model_facts lists models probed by the
    # renderer. The name alone proves neither file provenance nor visibility.
    light = facts.get("light_probes")
    models = light.get("models") if isinstance(light, dict) else None
    names = {m["name"].lower() for m in models if isinstance(m, dict)
             and isinstance(m.get("name"), str)} if isinstance(models, list) else set()
    return sim["hash"], names


def main(args=None):
    cli = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    cli.add_argument("--kjk", required=True, type=Path, help="исполняемый файл KJK 0.26.1")
    cli.add_argument("--pack", required=True, type=Path, help="каталог со spire-manifest.json и Override")
    cli.add_argument("--subject", choices=SUBJECTS, default="player", help="внешность героя для теста")
    cli.add_argument("--game", required=True, type=Path, help="каталог данных KOTOR I")
    cli.add_argument("--out", required=True, type=Path, help="новый каталог вне игры")
    cli.add_argument("--dry-run", action="store_true", help="проверить пути и показать план без запуска")
    a = cli.parse_args(args)
    exe, game, out = inputs(a)
    pack = a.pack.expanduser().absolute()
    require(not out.is_relative_to(pack.resolve()), "Сохраняй снимки вне каталога мода.")
    manifest_sha, files = manifest(pack)
    body, head = SUBJECTS[a.subject]
    print(f"Проверено файлов {len(files)}. {body}/{head}, {SWITCH}=off, {PORTRAITS}={portrait_mode(files)}.")
    if portrait_mode(files) == "on":
        print("Для масок _slp.tga нужен Spire Light Engine 1.1.0.")
    if a.dry_run:
        for mode in MODES:
            print(f"pack={mode}", json.dumps(command(exe, f"<temp>/{mode}/profile.toml", a.subject),
                                             ensure_ascii=False))
        return
    images, states, probes = {}, {}, {}
    binary = digest(exe)
    names = {f[:-4] for f in files if f.endswith(".mdl")} | {body, head}
    with tempfile.TemporaryDirectory(prefix="spire-characters-", dir=out.parent) as temp:
        for mode in MODES:
            print(f"pack={mode}", flush=True)
            work = Path(temp).resolve() / mode
            cmd = command(exe, work / "profile.toml", a.subject)
            output = run(cmd, work, game, mode, pack, files)
            read, log = run_files(work, output)
            require("The game starts without it." not in log and "its mods are left out" not in log,
                    "KJK пропустил слой или профиль. Сравнение отменено.")
            probes[mode] = {}
            for tick in TICKS:
                before, left = state(read(f"before{tick}.json"), tick)
                after, right = state(read(f"after{tick}.json"), tick)
                require(before == after == states.setdefault(tick, before),
                        f"На такте {tick} отличаются состояния симуляции.")
                probes[mode][tick] = sorted((left | right) & names)
                png = read(f"shot{tick}.png")
                check_png(png)
                images[f"{tick}-{mode}.png"] = png
            require(binary == digest(exe), "Во время проверки изменился клиент.")
            if mode == "on":
                verify_files(work / "assets", files)
    require(manifest(pack) == (manifest_sha, files), "За время проверки изменился комплект.")
    different = {tick: images[f"{tick}-off.png"] != images[f"{tick}-on.png"] for tick in TICKS}
    report = dict(module=MODULE, body=body, head=head, subject=a.subject, binary_sha256=binary,
                  spire_models="off", spire_portraits=portrait_mode(files),
                  manifest_sha256=manifest_sha, files=files, sim_hash=states,
                  light_probe_names=probes, png_bytes_differ=different,
                  png_sha256={k: hashlib.sha256(v).hexdigest() for k, v in images.items()})
    out.mkdir()
    for name, blob in images.items():
        (out / name).write_bytes(blob)
    (out / "report.json").write_text(json.dumps(report, indent=2) + "\n", encoding="utf-8")
    print(f"Сохранено {len(TICKS)} пар кадров в {out}. По байтам PNG различаются {sum(different.values())}.")
    print("Сравни кадры вручную. Различие PNG не подтверждает видимость модели.")


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, RuntimeError, subprocess.SubprocessError, struct.error) as exc:
        sys.exit(f"Проверка прервана. {exc}")
