"""Build the two optional K1 look packs solely from pinned Spire Light releases."""

import argparse
from decimal import Decimal
import hashlib
from pathlib import Path
import re
import tomllib
import zipfile

DIST = Path(__file__).resolve().parents[2] / "dist"
VERSION = "1.0.0"
FULL = "0.2.0/Spire-Light-Full-0.2.0.zip"
HAZE = "0.4.0/Spire-Light-Dantooine-Haze-0.4.0.zip"
HASHES = {
    FULL: "125c74ee248af226eac5edd23f2f91d8ba0432250d0215559d680cfac9dad234",
    HAZE: "18d2d62d505be8d95a3ef98aa15856d6294b7aa003938169f3daa8373cad72aa",
}
DECKS = ("end_m01aa", "end_m01ab")


def looks(source, modules):
    path = DIST / source
    with path.open("rb") as file:
        if hashlib.file_digest(file, "sha256").hexdigest() != HASHES[source]:
            raise ValueError(f"Unexpected Spire Light source: {source}")
        with zipfile.ZipFile(file) as archive:
            return {module: archive.read(f"looks/{module}.toml").decode("utf-8")
                    for module in modules}


def manifest(mod_id, name, description, order):
    text = f"""[mod]
id = "{mod_id}"
name = "{name}"
version = "{VERSION}"
game = "k1"
tier = 1
engine_api = "0.4"
repository = "https://github.com/DevilfrostNad/Spire-Light"
description = "{description}"
redistributable = false

{order}

[capabilities]
assets = true
"""
    tomllib.loads(text)
    return text


def panels():
    # KJK 0.26.1 look_file::load selects one entire file via Resolver::mod_file.
    # Preserve Full's material and atmosphere tables. Never supersede Lite.
    files = {"mod.toml": manifest(
        "sl-panels", "Мягкая подсветка",
        "Приборы в обоих отсеках Эндар Спайр светятся на 15% слабее. Нужен пакет Full.",
        '[requires]\nmods = ["spire-light-full"]',
    )}
    for module, text in looks(FULL, DECKS).items():
        expected = tomllib.loads(text)
        for panel in ("lhr_panl01", "lhr_panl02", "lhr_panl03"):
            table = expected["texture"][panel]
            level = Decimal(str(table["emissive_strength"])) * Decimal("0.85")
            table["emissive_strength"] = float(level)
            header = re.escape(f"[texture.{panel}]")
            text, count = re.subn(rf"(?m)^{header}\nemissive_strength = [0-9.]+$",
                                  f"[texture.{panel}]\nemissive_strength = {level}", text)
            if count != 1:
                raise ValueError(f"Missing panel in {module}: {panel}")
        if tomllib.loads(text) != expected:
            raise ValueError(f"Unexpected look changes in {module}")
        files[f"looks/{module}.toml"] = text
    return files


def hills():
    text = looks(HAZE, ["danm14aa"])["danm14aa"]
    expected = tomllib.loads(text)
    for key, value in {"start": 38.0, "density": 0.0032, "most": 0.14}.items():
        expected["sky_haze"][key] = value
        text = re.sub(rf"(?m)^{key} = [0-9.]+$", f"{key} = {value}", text)
    if tomllib.loads(text) != expected:
        raise ValueError("Unexpected haze changes in danm14aa")
    return {
        "mod.toml": manifest(
            "sl-hills", "Дальние холмы",
            "Дымка вокруг Анклава на Дантуине начинается на шесть метров дальше и становится прозрачнее.",
            '[order]\noptional_after = ["spire-light-dantooine-haze"]',
        ),
        "looks/danm14aa.toml": text,
    }


def package(out):
    out.mkdir(parents=True, exist_ok=True)
    for files in (panels(), hills()):
        mod = tomllib.loads(files["mod.toml"])["mod"]
        target = out / f"{mod['id']}-{VERSION}.zip"
        # Tiny text files, stored uncompressed so zlib versions cannot alter hashes.
        with zipfile.ZipFile(target, "w", compression=zipfile.ZIP_STORED) as archive:
            for name, text in sorted(files.items()):
                entry = zipfile.ZipInfo(name, (1980, 1, 1, 0, 0, 0))
                entry.create_system = 3
                entry.external_attr = 0o100644 << 16
                archive.writestr(entry, text.encode("utf-8"))
        print(hashlib.sha256(target.read_bytes()).hexdigest(), target.name, sep="  ")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--out", type=Path, required=True)
    package(parser.parse_args().out)
