#!/usr/bin/env python3
"""Spire Light 0.8.3. Собрать мод персонажей и снаряжения для KOTOR I из локальных файлов."""
from __future__ import annotations

import argparse
from contextlib import ExitStack
from dataclasses import dataclass
import hashlib
import json
import os
from pathlib import Path
import re
import stat
import struct
import subprocess
import sys
import tempfile
import zipfile

# Keep the KJK pack version shared with the launcher. The standalone
# Python kit ships independently of that local pack format.
VERSION = "0.8.0"
KIT_VERSION = "0.8.3"
MOD_ID = "spire-light-characters"
DS = "https://deadlystream.com/files/file/"
SOURCES = {
    "jc": dict(label="Форма Республики", author="JCarter426", name="JC's Republic Soldier Fix for K1",
               version="1.4.0", url=DS + "1180-jcs-republic-soldier-fix-for-k1/"),
    "redrob": dict(label="Герой и экипаж", author="redrob41", name="4x Upscale+ Character Textures & Model Fixes",
                   version="0.52.0", url=DS + "2659-4x-upscale-character-textures-model-fixes/"),
    "trask": dict(label="Лицо Траска", author="K1CP team", name="KOTOR 1 Community Patch",
                  version="local", url="https://github.com/KOTORCommunityPatches/K1_Community_Patch"),
    "carth": dict(label="Голова и волосы Карта", author="Elayerfawkes45",
                  name="Carth head remesh higher poly and retextured (v2)",
                  version="1.0.0", url=DS + "2881-carth-head-remesh-higher-poly-and-retextured-v2/"),
    "party": dict(label="Карт и Бастила", author="redrob41", name="Party Model fixes and HD Bastila",
                  version="1.0.0", url=DS + "1273-party-model-fixes-and-hd-bastila/"),
    "dorak": dict(label="Мастер Дорак", author="Elayerfawkes45", name="(Kotor 1) Master Dorak remesh and retextured",
                  version="1.0.0", url=DS + "2844-kotor-1-master-dorak-remesh-and-retextured/"),
}
# Keep the six author links in the standalone Tk window unchanged. Extra
# inputs are available in the CLI and the native launcher's model selector.
INPUTS = {
    **SOURCES,
    "citizens": dict(SOURCES["redrob"], label="Жители планет"),
    "gear": dict(label="Броня, оружие, дроиды", author="Свой набор", name="Броня, оружие, дроиды",
                 version="local", url=""),
}
MOD_TOML = f'''[mod]
id = "{MOD_ID}"
name = "Spire Light - Characters"
version = "{VERSION}"
game = "k1"
tier = 1
engine_api = "0.4"
description = "Локальный комплект персонажей KOTOR I. Источники и состав перечислены в spire-manifest.json."
redistributable = false

[capabilities]
assets = true
'''
# The first source supplying a complete family owns all of its files,
# including its material sidecars. Do not mix a different UV layout into it.
RULES = {
    "uniform": (r"n_repsold(?:_f)?", ("jc", "redrob")),
    "trask": (r"n_traskh", ("trask", "redrob")),
    "carth_head": (r"p_carthh", ("carth", "party", "redrob")),
    "carth_suit": (r"p_carthbb", ("party", "redrob")),
    "bastila_head": (r"p_bastilah", ("party", "redrob")),
    "bastila_suit": (r"p_bastilabb", ("party", "redrob")),
    "cand_head": (r"p_candh", ("redrob",)),
    "cand_suit": (r"p_candbb", ("redrob",)),
    "jolee_head": (r"p_joleeh", ("redrob",)),
    "jolee_suit": (r"p_joleebb", ("redrob",)),
    "juhani_head": (r"p_juhanih", ("redrob",)),
    "juhani_suit": (r"p_juhanibb", ("redrob",)),
    "mission_head": (r"p_missionh", ("redrob",)),
    "mission_suit": (r"p_missionbb", ("redrob",)),
    "dorak": (r"n_dorakh", ("dorak", "redrob")),
    "player_head": (r"p[fm]h[abc]0[1-5]", ("redrob",)),
    "player_cloth": (r"p[fm]bb[sml]", ("redrob",)),
    "soldier_head": (r"n_repsold(?:_f)?h", ("redrob",)),
}
# Exact K1 model and texture stems. These families do not take generic
# numbered variants or extra material sidecars.
CITIZENS = {
    "bith": ("n_bith", ("n_bith01",)),
    "selkath": ("n_selkath", ("n_selkath01", "n_selkath01b", "n_selkath02", "n_selkath03")),
    "dustil_head": ("n_dustilh", ("n_dustilh01",)),
    "yuthura_head": ("n_uthurah", ("n_uthurah",)),
}
EXT = ("mdl", "mdx", "tga", "tpc", "txi")
MAX_FILE = 256 << 20
MAX_TOTAL = 6 << 30
MAX_ENTRIES = 100_000
CHUNK = 1 << 20
REPORT = "spire-manifest.json"
CREDITS = "CREDITS.txt"
MAP_SUFFIXES = ("_n", "_rm", "_e", "_h", "_slp")
MASK_TEXTURE = re.compile(r"(?:n_traskh|p_carthh01|p_bastilah04|p[fm]h[abc]0[1-5](?:d[1-3]?)?)")
HEADS = ("n_traskh", "p_bastilah", "p_carthh")
FACIAL_SETTINGS = b"# Spire Light\n[speech]\ncoarticulation = true\n\n[eyelids]\ngain = 1.08\nmax_turn = 30.0\n"
# Only the launcher's exact presets are safe to load, never arbitrary TOML.
FACIAL_PRESETS = {hashlib.sha256(data).hexdigest(): data for data in (
    FACIAL_SETTINGS,
    b"# Spire Light\n[speech]\ncoarticulation = true\n",
    b"# Spire Light\n[eyelids]\ngain = 1.08\nmax_turn = 30.0\n",
)}


def gear_pattern(root, model="", texture=""):
    """Capture the shared K1 root. Use model=None for texture-only sets."""
    mesh = "" if model is None else rf"{model}\.(?:mdl|mdx)|"
    return re.compile(rf"({root})(?:{mesh}{texture}(?:_n|_rm|_e|_h)?\.(?:tga|tpc|txi))")


# Mirror installer/characters. Restrict model numbers and texture numbers
# separately. A texture with the same prefix as a model is not a new model.
GEAR = {
    "armor": (
        gear_pattern(r"p[fm]b[cfh]", "[sml]", "0[1-7]"),
        gear_pattern(r"p[fm]b[de]", "[sml]", "0[1-8]"),
        gear_pattern(r"p[fm]bg", "[sml]", "0[1-6]"),
        gear_pattern("n_sithsoldier", texture="0[1-3]"),
        gear_pattern("n_mandalorian", model=None, texture="0[1-3]"),
    ),
    "robes": (gear_pattern(r"p[fm]bi", "[sml]", "0[1-4]"),),
    "weapons": (
        gear_pattern(r"w_(?:(?:blstrpstl|blstrrfl|blstrcrbn|hvyblstr|lngswrd)_00[1-5]"
                     r"|(?:rptnblstr|shortswrd)_00[1-3]|hvrptbltr_00[12]|vbroswrd_00[1-6]|vbroshort_00[1-4])"),
    ),
    "droids": (
        gear_pattern(r"p_(?:hk47|t3m3)", texture="_01"),
        gear_pattern("c_drdprot", texture="0[1-4]"),
        gear_pattern("c_drdwar", texture="0[1-5]"),
        gear_pattern("c_drdastro", texture="0[1-3]"),
        gear_pattern(r"c_drd(?:probe|sentry|assassin)", texture="01"),
    ),
}
EXCLUDED_SOURCE_FOLDER = re.compile(
    r"(?:^|[^a-z0-9])(?:(?:sw)?k(?:otor)?[ ._-]*(?:2|ii)|tsl(?:rcm)?|"
    r"sith[ ._-]*lords|old[ ._-]*republic[ ._-]*(?:2|ii)|backups?|uninstall)(?:$|[^a-z0-9])")
GEAR_PATCHER = re.compile(r"(?:^|[^a-z0-9])tslpatcher(?:$|[^a-z0-9])")


def gear_resource(name):
    for family, patterns in GEAR.items():
        for pattern in patterns:
            match = pattern.fullmatch(name)
            if match:
                return family, match[1]
    return None, None


def require(ok, message):
    if not ok:
        raise ValueError(message)


def map_base(stem):
    if stem == "n_selkath01b":
        return "n_selkath01"
    if stem.endswith(MAP_SUFFIXES):
        return stem.rpartition("_")[0]
    return None


def classify(source, name):
    """Match complete K1 resource names. Ignore scripts, portraits and tables."""
    if source == "gear":
        return gear_resource(name)[0]
    stem, _, ext = name.rpartition(".")
    companion = ext in ("tga", "tpc", "txi") and stem.endswith(MAP_SUFFIXES)
    if companion:
        stem, _, suffix = stem.rpartition("_")
        # Match exactly the diffuse names supported by the portrait shader.
        if suffix == "slp" and (ext != "tga" or not MASK_TEXTURE.fullmatch(stem)):
            return None
    if ext not in EXT or not re.fullmatch(r"[a-z0-9_]{1,16}", stem):
        return None
    if source == "citizens":
        if companion:
            return None
        for family, (model, textures) in CITIZENS.items():
            allowed = (model,) if ext in ("mdl", "mdx") else textures
            if stem in allowed:
                return family
        return None
    for family, (pattern, providers) in RULES.items():
        if source not in providers:
            continue
        if ext in ("mdl", "mdx"):
            suffix = ""
        else:
            suffix = r"(?:d[1-3]?)?" if family == "player_head" else r"(?:\d{2})?"
            if not companion:
                suffix += r"(?:_?b|n|_?bump)?"
        if re.fullmatch(pattern + suffix, stem):
            return family
    return None


def link(path):
    attrs = path.lstat()
    return stat.S_ISLNK(attrs.st_mode) or bool(getattr(attrs, "st_file_attributes", 0) & 0x400)


@dataclass
class Entry:
    name: str
    source: str
    family: str
    parent: str
    size: int
    path: Path | zipfile.ZipInfo
    archive: zipfile.ZipFile | None = None

    def open(self):
        if self.archive:
            return self.archive.open(self.path)
        require(not link(self.path) and self.path.is_file(), f"Источник изменился. {self.name}")
        return self.path.open("rb")


def walk(root):
    def fail(err):
        raise err

    for directory, dirs, filenames in os.walk(root, onerror=fail, followlinks=False):
        for sub in dirs:
            require(not link(Path(directory) / sub), f"В исходной папке есть ссылка. {sub}")
        for name in filenames:
            p = Path(directory) / name
            require(not link(p) and p.is_file(), f"Нужен обычный файл. {name}")
            yield p.relative_to(root).as_posix(), p.stat().st_size, p


def zip_entries(archive):
    for item in archive.infolist():
        name = item.orig_filename.replace("\\", "/")
        require(not (name.startswith("/") or ":" in name or "\0" in name or ".." in name.split("/")
                     or stat.S_ISLNK(item.external_attr >> 16)), "ZIP содержит ссылку или небезопасный путь.")
        if not item.is_dir():
            yield name, item.file_size, item


def skip_folder(key, name):
    return (name.startswith(".") or name == "__macosx" or "reference normal" in name
            or "player clothing" in name or EXCLUDED_SOURCE_FOLDER.search(name) is not None
            or (key != "trask" and name == "tslpatchdata")
            or (key == "gear" and (name.endswith((" ", ".")) or GEAR_PATCHER.search(name) is not None)))


def scan(keys, path, stack):
    """Read one directory or archive once, retaining independent source rules."""
    archive = None
    directory = path.is_dir()
    root = path.name if directory else path.stem
    for key in keys:
        require(not skip_folder(key, root.lower()), "Выбери папку или ZIP с моделями для KOTOR I.")
        if directory and path.name.strip().lower() == "override":
            require(not skip_folder(key, path.parent.name.lower()),
                    "Выбери папку Override из комплекта для KOTOR I.")
    if directory:
        items = walk(path)
    else:
        require(path.suffix.lower() == ".zip" and zipfile.is_zipfile(path),
                "Выбери папку или ZIP. Архивы 7z и RAR сначала распакуй.")
        archive = stack.enter_context(zipfile.ZipFile(path))
        items = zip_entries(archive)
    groups = {key: {} for key in keys}
    for count, (raw, size, item) in enumerate(items, 1):
        require(count <= MAX_ENTRIES, "Слишком много файлов. Выбери папку одного мода.")
        *dirs, name = raw.lower().split("/")
        for key, seen in groups.items():
            if key == "gear" and not raw.rsplit("/", 1)[-1].isascii():
                continue
            if any(skip_folder(key, s) for s in dirs):
                continue
            family = classify(key, name)
            if not family:
                continue
            require(name not in seen, f"{key} содержит несколько вариантов {name}. Выбери одну версию или подпапку.")
            require(0 < size <= MAX_FILE, f"Нулевой или слишком большой файл. {name}")
            if archive:
                require(not (item.flag_bits & 1), f"Зашифрованный файл. {name}")
            seen[name] = Entry(name, key, family, "/".join(dirs), size, item, archive)
    for key, seen in groups.items():
        require(seen, f"{INPUTS[key]['label']} — в источнике нет поддерживаемых файлов K1.")
    return groups


def validate_group(files, key, family):
    names = set(files)
    if key == "gear":
        parents = {}
        for name, entry in files.items():
            _, root = gear_resource(name)
            require(parents.setdefault(root, entry.parent) == entry.parent,
                    f"Все варианты модели и текстуры {root} должны лежать в одной папке.")
    models = {n[:-4] for n in names if n.endswith(".mdl")}
    data = {n[:-4] for n in names if n.endswith(".mdx")}
    require(models == data, f"Неполная пара MDL/MDX у {key}. {', '.join(sorted(models ^ data))}")
    for m in models:
        require(files[m + ".mdl"].parent == files[m + ".mdx"].parent,
                f"Файлы модели {m} должны лежать рядом.")
    tpc = {n[:-4] for n in names if n.endswith(".tpc")}
    tga = {n[:-4] for n in names if n.endswith(".tga")}
    txi = {n[:-4] for n in names if n.endswith(".txi")}
    require(not tpc & tga, "Выбери один формат TPC или TGA для " + ", ".join(sorted(tpc & tga)))
    require(txi <= tpc | tga, "TXI без своей текстуры. " + ", ".join(sorted(txi - (tpc | tga))))
    images = {n[:-4]: f for n, f in files.items() if n.endswith((".tga", ".tpc"))}
    for stem in txi:
        require(files[stem + ".txi"].parent == images[stem].parent,
                f"TXI и текстура {stem} должны лежать рядом.")
    for stem, image in images.items():
        if base := map_base(stem):
            require(not (stem.endswith("_slp") and base + "_rm" in images),
                    f"Для {base} выбери одну карту. Маска _slp.tga несовместима с _rm.")
            require(base in images and images[base].parent == image.parent,
                    f"Для карты {stem} нужна базовая текстура {base} в той же папке. Выбери текстуру из того же комплекта.")
            if key != "gear":
                model = (CITIZENS[family][0] if key == "citizens"
                         else re.match(RULES[family][0], base).group())
                require(model not in models or files[model + ".mdl"].parent == image.parent,
                        f"Карта {stem} и модель {model} должны лежать рядом.")
    if key == "jc":
        require({"n_repsold", "n_repsold_f"} <= models and "n_repsold_f01" in tga | tpc,
                "Для формы JC выбери весь Override с обеими моделями и текстурой N_RepSold_F01.")
    if key == "trask":
        require("n_traskh" in models, "Для Траска нужна пара N_TraskH.mdl и N_TraskH.mdx.")
    if key == "dorak":
        require("n_dorakh" in models, "Для Дорака нужна пара N_DorakH.mdl и N_DorakH.mdx.")
    if key == "carth":
        require("p_carthh" in models and "p_carthh01" in tga | tpc,
                "Для Карта нужны P_CarthH.mdl, P_CarthH.mdx и текстура P_CarthH01.")
    if key == "party" and family == "bastila_head":
        require("p_bastilah" in models and "p_bastilah04" in tga | tpc,
                "Для Бастилы выбери модель и текстуру P_BastilaH04 из одного комплекта.")


def choose(available, progress):
    chosen, decisions = {}, []
    families = {family: providers for family, (_, providers) in RULES.items()}
    families.update(dict.fromkeys(CITIZENS, ("citizens",)))
    families.update(dict.fromkeys(GEAR, ("gear",)))
    for family, providers in families.items():
        sources = []
        for key in providers:
            files = {n: f for n, f in available.get(key, {}).items() if f.family == family}
            if files:
                sources.append((key, files))
        if not sources:
            continue
        key, files = sources[0]
        validate_group(files, key, family)
        chosen.update(files)
        discarded = {k: sorted(fs) for k, fs in sources[1:]}
        decisions.append(dict(family=family, winner=key, excluded=discarded))
        if discarded:
            other = ", ".join(INPUTS[k]["label"] for k in discarded)
            progress(f"{INPUTS[key]['label']} · выбран {INPUTS[key]['author']}. Исключены совпадения с {other}.")
    require(chosen and sum(f.size for f in chosen.values()) <= MAX_TOTAL, "Проверь объём выбранных файлов.")
    return chosen, decisions


def check_header(name, head, size, sizes):
    """Quick format gates. These are not a full KJK model or texture decoder."""
    invalid = f"Повреждён или не поддерживается файл {name}."
    ext = name[-3:]
    if ext == "mdl":
        require(size >= 288, invalid)
        marker, payload, mdx, variant = struct.unpack_from("<4I", head)
        require(variant not in (4_285_200, 4_285_872), f"Модель для KOTOR II. {name}")
        root = struct.unpack_from("<I", head, 52)[0]
        require(marker == 0 and payload == size - 12 and 196 <= root <= payload - 80, invalid)
        require(mdx == sizes.get(name[:-3] + "mdx"), f"Размер MDX не совпадает с заголовком {name}.")
    elif ext == "tga":
        require(size > 18, invalid)
        w, h, depth = struct.unpack_from("<HHB", head, 12)
        kind = head[2]
        if name.endswith("_slp.tga"):
            require(kind in (2, 10) and depth in (24, 32) and head[1] == 0,
                    f"Для маски {name} нужен цветной TGA в формате RGB или RGBA.")
        valid = ((kind in (1, 9) and depth == 8 and head[1] == 1 and head[7] in (16, 24, 32))
                 or (kind in (2, 10) and depth in (8, 16, 24, 32))
                 or (kind in (3, 11) and depth in (8, 16)))
        require(valid and 0 < w <= 16384 and 0 < h <= 16384 and head[1] in (0, 1), invalid)
        palette = struct.unpack_from("<H", head, 5)[0] * ((head[7] + 7) // 8) if head[1] else 0
        pixels = 1 if kind >= 9 else w * h
        require(18 + head[0] + palette + pixels * (depth // 8) <= size,
                invalid + " Недостаточно данных TGA. Экспортируй текстуру заново.")
    elif ext == "tpc":
        require(size > 128, invalid)
        compressed = struct.unpack_from("<I", head)[0]
        w, h, fmt, levels = struct.unpack_from("<HHBB", head, 8)
        require(0 < w <= 16384 and 0 < h <= 16384 and levels <= 16
                and fmt in ((2, 4) if compressed else (1, 2, 4)), invalid)
        required = 128
        for level in range(max(levels, 1)):
            a, b = max(w >> level, 1), max(h >> level, 1)
            if compressed:
                blocks = ((a + 3) // 4) * ((b + 3) // 4) * (8 if fmt == 2 else 16)
                require(level or compressed >= blocks, invalid)
                required += blocks if level else compressed
            else:
                required += a * b * (3 if fmt == 2 else fmt)
        require(required <= size, invalid)
    elif ext == "txi":
        require(size <= 1 << 20 and not head.startswith((b"MZ", b"\x7fELF")), invalid)


class TgaImage:
    """Track pixel and packet boundaries while streaming the original file."""

    def __init__(self, name, head):
        self.name = name
        self.offset = 0
        self.tail = b""
        w, h, depth = struct.unpack_from("<HHB", head, 12)
        self.stride = depth // 8
        self.left = w * h
        palette = struct.unpack_from("<H", head, 5)[0] * ((head[7] + 7) // 8) if head[1] else 0
        self.next = 18 + head[0] + palette
        if head[2] < 9:
            self.next += self.left * self.stride
            self.left = 0

    def feed(self, block):
        self.tail = (self.tail + block[-26:])[-26:]
        end = self.offset + len(block)
        while self.left and self.next < end:
            packet = block[self.next - self.offset]
            count = (packet & 127) + 1
            if count > self.left:
                raise ValueError(f"Пакет RLE выходит за границы TGA в {self.name}. "
                                 "Экспортируй текстуру заново без сжатия.")
            self.left -= count
            self.next += 1 + (1 if packet & 128 else count) * self.stride
        self.offset = end

    def finish(self):
        last = self.offset
        if last >= 18 + 26 and self.tail[8:] == b"TRUEVISION-XFILE.\x00":
            last -= 26
            for offset in struct.unpack_from("<II", self.tail):
                if offset:
                    last = min(last, offset)
        require(not self.left and self.next <= last,
                f"Недостаточно данных пикселей TGA в {self.name}. Проверь исходную текстуру или экспортируй её заново.")


def transfer(entry, dest, sizes, shapes):
    digest = hashlib.sha256()
    image = None
    total = 0
    with ExitStack() as stack:
        src = stack.enter_context(entry.open())
        target = stack.enter_context((dest / entry.name).open("xb")) if dest else None
        for block in iter(lambda: src.read(CHUNK), b""):
            if not total:
                check_header(entry.name, block, entry.size, sizes)
                if entry.name.endswith(".tpc"):
                    w, h, fmt = struct.unpack_from("<HHB", block, 8)
                    shapes[entry.name[:-4]] = (w, h, fmt == 1, h == 6 * w)
                elif entry.name.endswith(".tga"):
                    w, h, depth = struct.unpack_from("<HHB", block, 12)
                    image = TgaImage(entry.name, block)
                    kind = block[2] & ~8
                    shapes[entry.name[:-4]] = (w, h, kind == 3 or (kind == 2 and depth == 8), False)
            total += len(block)
            require(total <= entry.size, f"Размер изменился. {entry.name}")
            if image:
                image.feed(block)
            digest.update(block)
            if target:
                target.write(block)
    require(total == entry.size, f"Недостаточно данных. {entry.name}")
    if image:
        image.finish()
    return dict(name=entry.name, source=entry.source, family=entry.family,
                size=total, sha256=digest.hexdigest())


def validate_maps(shapes):
    for stem, (w, h, grey, cube) in shapes.items():
        if base := map_base(stem):
            bw, bh, _, bcube = shapes[base]
            require(not (cube or bcube) and w * bh == h * bw,
                    f"Проверь пропорции и формат карты {stem} ({w}×{h}) для текстуры {base} ({bw}×{bh}). "
                    "Выбери двумерные изображения с одинаковым соотношением сторон.")
            require(not (grey and stem.endswith(("_n", "_rm"))), f"Для карты {stem} нужны цветовые каналы.")


def credits(providers):
    lines = ["Spire Light 0.8.0 · KOTOR I · Local build",
             "Local use only. Keep the original readmes. Do not upload this assembled folder.",
             "Sources selected by the user. Versions below identify the target editions, not a file signature.", ""]
    for k in providers:
        info = INPUTS[k]
        lines.extend([f"{info['name']} · {info['version']} · {info['author']}", info["url"]])
        if k == "jc":
            lines.append("CC BY-NC 4.0  https://creativecommons.org/licenses/by-nc/4.0/")
        lines.extend(["Selected resources copied unchanged. Original assets belong to their respective owners.", ""])
    return "\n".join(lines)


def build(sources, out, dry_run=False, progress=print):
    require(sources and set(sources) <= set(INPUTS), "Выбери хотя бы один источник.")
    raw = Path(out).expanduser()
    require(not raw.is_symlink() and not raw.exists(), "Укажи новую папку результата. Существующие файлы сохранены.")
    dest = raw.resolve()
    require(dest.parent.is_dir(), "Сначала выбери существующую родительскую папку.")
    with ExitStack() as stack:
        by_path = {}
        for key in INPUTS:
            if key not in sources:
                continue
            path = Path(sources[key]).expanduser()
            require(path.exists() and not link(path), f"Не найден обычный источник. {key}")
            path = path.resolve(strict=True)
            require(not dest.is_relative_to(path), "Папка результата должна быть вне источника.")
            # Compare exact paths, including on case-sensitive Windows volumes.
            by_path.setdefault(str(path), []).append(key)
        available = {}
        for path, keys in by_path.items():
            progress(" + ".join(INPUTS[key]["label"] for key in keys) + " · проверка")
            available.update(scan(keys, Path(path), stack))
        selected, decisions = choose(available, progress)
        sizes = {name: f.size for name, f in selected.items()}
        used = sorted({f.source for f in selected.values()})
        count = sum(n.endswith(".mdl") for n in sizes)
        summary = f"Моделей — {count}, файлов — {len(sizes)}, объём — {sum(sizes.values())/1048576:.1f} МиБ."
        progress(summary)
        root = None
        if not dry_run:
            tmp = Path(stack.enter_context(tempfile.TemporaryDirectory(dir=dest.parent, prefix=".spire-")))
            root = tmp / "pack"
            (root / "Override").mkdir(parents=True)
        shapes = {}
        rows = [transfer(selected[n], root / "Override" if root else None, sizes, shapes) for n in sorted(sizes)]
        validate_maps(shapes)
        if dry_run:
            return "Проверка пройдена. " + summary
        manifest = dict(schema=1, version=VERSION, game="k1", sources={k: INPUTS[k] for k in used},
                        decisions=decisions, files=rows)
        (root / REPORT).write_text(json.dumps(manifest, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
        (root / "mod.toml").write_text(MOD_TOML, encoding="utf-8")
        (root / CREDITS).write_text(credits(used), encoding="utf-8")
        require(not dest.exists() and not dest.is_symlink(), "Папка результата уже занята.")
        root.rename(dest)
        return f"Готово. {summary}\n{dest}"


def verify_profiles(folder, profiles, selected):
    require(folder.is_dir() and not link(folder), "Нет папки профилей мимики.")
    checksum = profiles[0].get("sha256") if profiles else None
    require(isinstance(checksum, str) and checksum in FACIAL_PRESETS, "Неверный профиль мимики.")
    settings = FACIAL_PRESETS[checksum]
    expected = {}
    for stem in HEADS:
        mdl = selected.get(stem + ".mdl")
        if mdl:  # choose has already checked the MDX and its owner.
            name = f"models/{stem}.toml"
            expected[name] = dict(name=name, source=mdl.source, family=mdl.family, generated=True,
                                  size=len(settings), sha256=checksum)
    require(expected and len(expected) == len(profiles)
            and {"models/" + p.name for p in folder.iterdir()} == set(expected),
            "Неверный состав профилей мимики.")
    for row in profiles:
        name = row.get("name")
        require(isinstance(name, str) and type(row.get("size")) is int and expected.pop(name, None) == row,
                "Неверный профиль мимики.")
        file = folder.parent / name
        require(not link(file) and file.is_file() and file.stat().st_size == len(settings)
                and file.read_bytes() == settings, f"Профиль мимики изменился. {name}")


def verify(out, progress=print):
    out = Path(out).expanduser()
    require(out.is_dir() and not link(out), "Выбери собранную папку Spire Light.")
    names = {"mod.toml", REPORT, CREDITS, "Override"}
    if (out / "models").is_dir():
        names.add("models")
    require({p.name for p in out.iterdir()} == names and not any(link(p) for p in out.iterdir()),
            "Состав папки изменился. Собери комплект заново.")
    for name in names - {"Override", "models"}:
        require((out / name).is_file() and (out / name).stat().st_size < 8 << 20, "Проверь служебные файлы.")
    require((out / "mod.toml").read_text(encoding="utf-8") == MOD_TOML, "Другая версия mod.toml.")
    manifest = json.loads((out / REPORT).read_text(encoding="utf-8"))
    require(isinstance(manifest, dict) and manifest.get("schema") == 1 and manifest.get("game") == "k1"
            and manifest.get("version") == VERSION, "Неподходящий манифест.")
    rows = manifest.get("files")
    require(isinstance(rows, list) and rows, "Комплект пуст.")
    folder = out / "Override"
    require(folder.is_dir(), "Нет папки Override.")
    actual = {f.name: f for f in folder.iterdir()}
    profiles = [row for row in rows if isinstance(row, dict) and row.get("generated") is True]
    require(len(rows) == len(actual) + len(profiles), "Состав Override изменился.")
    available = {}
    for row in rows:
        require(isinstance(row, dict), "Неверная запись манифеста.")
        if row.get("generated") is True:
            continue
        key, name = row.get("source"), row.get("name")
        require(isinstance(key, str) and key in INPUTS and isinstance(name, str) and name in actual,
                "Неизвестный источник или файл.")
        p = actual.pop(name)
        family = classify(key, name)
        require(family and not link(p) and p.is_file() and 0 < p.stat().st_size <= MAX_FILE,
                f"Недопустимый ресурс. {name}")
        available.setdefault(key, {})[name] = Entry(name, key, family, "", p.stat().st_size, p)
    used = sorted(available)
    require(manifest.get("sources") == {k: INPUTS[k] for k in used}
            and (out / CREDITS).read_text(encoding="utf-8") == credits(used),
            "Список источников изменился. Собери комплект заново.")
    selected, _ = choose(available, progress)
    sizes = {n: f.size for n, f in selected.items()}
    require(len(sizes) + len(profiles) == len(rows), "В комплекте есть конфликтующие ресурсы.")
    if profiles or "models" in names:
        verify_profiles(out / "models", profiles, selected)
    shapes = {}
    for row in rows:
        if row.get("generated") is not True:
            require(transfer(selected[row["name"]], None, sizes, shapes) == row, f"Файл изменился. {row['name']}")
    validate_maps(shapes)
    return f"Проверено файлов — {len(rows)}."


def compare(folder, out, progress=print):
    """Report potential filename collisions without changing either folder."""
    progress(verify(out))
    other = Path(folder).expanduser()
    require(other.is_dir() and not link(other), "Выбери папку Override без ссылок.")
    other = other.resolve(strict=True)
    pack = Path(out).expanduser().resolve(strict=True)
    require(not other.is_relative_to(pack) and not pack.is_relative_to(other),
            "Выбери отдельную папку Override игры или соседнего мода.")
    ours = {f.name for f in (pack / "Override").iterdir()}
    shared, masked, priority = set(), set(), set()
    for i, (name, _, _) in enumerate(walk(other), 1):
        require(i <= MAX_ENTRIES, "Слишком много файлов. Выбери только каталог Override.")
        name = name.rsplit("/", 1)[-1].lower()
        if name in ours:
            shared.add(name)
        elif name.endswith(".tpc") and name[:-3] + "tga" in ours:
            masked.add(name)
        elif name.endswith(".tga") and name[:-3] + "tpc" in ours:
            priority.add(name)
    progress(f"Сравнение с {other}")
    for names, title in ((masked, "Сторонние TPC могут скрыть наши TGA"),
                         (priority, "Наши TPC могут скрыть сторонние TGA"),
                         (shared, "Одинаковые имена, проверь порядок загрузки")):
        if names:
            progress(f"{title} ({len(names)}) — " + ", ".join(sorted(names)))
    return ("Найдено возможных совпадений по именам — "
            f"{len(masked) + len(priority) + len(shared)}. Проверена только выбранная папка.")


def install(kjk, out, progress=print):
    exe = Path(kjk).expanduser().resolve(strict=True)
    require(exe.name.lower() in ("kjk", "kjk.exe") and exe.is_file() and os.access(exe, os.X_OK),
            "Укажи доверенный исполняемый файл kjk или kjk.exe.")
    progress(verify(out))
    directory = str(Path(out).expanduser().resolve(strict=True))

    def command(action, *params):
        args = [str(exe), "mod", action, *params, "--game", "k1", "--json"]
        progress("kjk mod " + action + (" --dry-run" if "--dry-run" in params else ""))
        result = subprocess.run(args, stdin=subprocess.DEVNULL, capture_output=True,
                                encoding="utf-8", errors="replace")
        output = (result.stdout + "\n" + result.stderr).strip()
        require(result.returncode == 0, output[-1500:] or f"KJK завершился с кодом {result.returncode}.")
        try:
            reply = json.loads(result.stdout)
        except ValueError:
            raise ValueError(f"Не удалось прочитать ответ kjk mod {action}. Проверь профиль K1.") from None
        require(isinstance(reply, dict) and reply.get("ok") is True, "KJK не подтвердил операцию.")
        return reply

    found = command("inspect", directory)
    require(found.get("game") == "k1" and found.get("id") == MOD_ID,
            "KJK не распознал комплект Spire Light для KOTOR I.")
    plan = command("add", directory, "--dry-run")
    rev = plan.get("rev")
    require(plan.get("dry_run") is True and type(rev) is int and rev >= 0,
            "KJK не подтвердил пробный запуск. Профиль оставлен без изменений.")
    issues = plan.get("issues_added", [])
    for issue in issues:
        progress(f"Замечание KJK {issue['code']} · " + ", ".join(issue.get("mods", [])))
    require(not plan.get("pauses") and not any(i.get("paused") for i in issues),
            "KJK приостановит мод. Проверь конфликты в меню Mods перед добавлением.")
    # Guard against another manager changing the profile after the preview.
    result = command("add", directory, "--expect-rev", str(rev))
    if result.get("status") == "pending":
        return "Запрос ожидает подтверждения в KJK. Комплект пока не применён."
    require(not result.get("dry_run"), "KJK выполнил только проверку. Проверь профиль K1.")
    listing = command("list")
    row = next((r for r in listing.get("mods", []) if r.get("name") == MOD_ID), None)
    require(listing.get("game") == "k1" and row, "После добавления проверь комплект в профиле K1.")
    if not row.get("enabled") or row.get("paused"):
        return "Комплект есть в профиле K1, но не активен. Проверь его в меню Mods."
    if result.get("applies_on_next_start"):
        return "Комплект включён в профиле K1. Перезапусти KJK, чтобы применить изменения."
    return "Spire Light - Characters включён в профиле K1. Проверь порядок модов в меню Mods."


def main(argv=None):
    cli = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    for key, info in INPUTS.items():
        cli.add_argument("--" + key, type=Path, help=info["label"] + " · папка или ZIP")
    cli.add_argument("--upscale", type=Path, help="общая папка или ZIP для героя, жителей и экипировки. "
                                                    "Отдельные параметры этих групп имеют приоритет")
    cli.add_argument("--out", type=Path, required=True, help="папка комплекта")
    modes = cli.add_mutually_exclusive_group()
    modes.add_argument("--dry-run", action="store_true", help="только проверить выбранные источники")
    modes.add_argument("--verify", action="store_true", help="сверить уже собранный комплект")
    modes.add_argument("--install", type=Path, metavar="KJK", help="добавить готовую папку в активный профиль K1")
    cli.add_argument("--against", type=Path, help="сравнить с другой папкой Override при --verify")
    a = cli.parse_args(argv)
    require(not a.against or a.verify, "Для сравнения папок укажи --verify и --against.")
    sources = {k: getattr(a, k) for k in INPUTS if getattr(a, k) is not None}
    if a.upscale:
        for key in ("redrob", "citizens", "gear"):
            sources.setdefault(key, a.upscale)
    if a.install or a.verify:
        require(not sources, "Не указывай исходники при проверке или установке готовой папки.")
        if a.against:
            print(compare(a.against, a.out))
        else:
            print(verify(a.out) if a.verify else install(a.install, a.out))
    else:
        print(build(sources, a.out, a.dry_run))


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, zipfile.BadZipFile, RuntimeError, EOFError) as error:
        sys.exit(f"Остановлено. {error}")
