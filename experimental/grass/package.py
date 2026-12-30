"""Rebuild or verify the 0.4.0 artifacts. Needs only Python 3.11+."""
import argparse
from hashlib import sha256
from io import BytesIO
from pathlib import Path
import math
import tomllib
import zipfile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
OUT = ROOT / "dist/0.4.0"
SOURCE = ROOT / "source/dantooine"
LOOK = "looks/danm14aa.toml"
HAZE = "Spire-Light-Dantooine-Haze-0.4.0.zip"
DEMO = "Spire-Light-Grass.html"
KIT = "Spire-Light-Grass-K1-0.4.0"
CHECKS = (
    "README.md", "dantooine_check.py", "test_dantooine_check.py", "compare.html",
    "test-compare.cjs", "haze_check.py", "test_haze_check.py", "compare-haze.html",
)
INTRO = """# Spire Light 0.4.0 · Дантуин

Распакуй этот комплект в отдельную папку. Для установки через меню Mods в лаунчере KJK скачай [Dantooine Haze](https://github.com/DevilfrostNad/Spire-Light/raw/spire-light-v0.4.0/dist/0.4.0/Spire-Light-Dantooine-Haze-0.4.0.zip).

- [Интерактивная схема без игры](experimental/grass/Spire-Light-Grass.html)
- [Проверка дымки в стандартном KJK и сравнение травы в изменённом клиенте](testing/dantooine/README.md)
- [Патч дальности травы и тумана для самостоятельной сборки KJK](experimental/grass/README.md)
- [Лицензия на фрагменты KJK](experimental/dialogue/KJK-LICENSE.txt)

Клиент и файлы KOTOR I в комплект не входят.
"""


def require(ok, message):
    if not ok:
        raise ValueError(message)


def validate_mod(files):
    require(set(files) == {"mod.toml", LOOK, "README.md"}, "Unexpected mod contents")
    data = tomllib.loads(files["mod.toml"].decode())
    mod = data["mod"]
    require((mod["id"], mod["version"], mod["game"], mod["tier"], mod["engine_api"]) ==
            ("spire-light-dantooine-haze", "0.4.0", "k1", 1, "0.4"), "Wrong KJK mod identity")
    require(set(data) == {"mod", "capabilities"} and data["capabilities"] == {"assets": True},
            "Unexpected capabilities")
    look = tomllib.loads(files[LOOK].decode())
    require(set(look) == {"sky_haze"}, "Only sky haze is allowed in this look")
    h = look["sky_haze"]
    limits = {"start": (0, 5000), "source": (0, 5000), "source_fade": (1, 5000),
              "density": (0, 1), "most": (0, 1), "dim": (0, 1), "gain": (0, 64),
              "history": (0, 0.98)}
    require(h.keys() == limits.keys(), "Unexpected sky haze keys")
    for key, (lo, hi) in limits.items():
        require(type(h[key]) is float and lo <= h[key] <= hi, f"Invalid {key}")
    require(h["start"] == 32 and h["source"] > h["start"] and h["most"] == 0.16, "Wrong range")
    # KJK sky_haze.wesl coverage before any weather multiplier.
    for depth, percent in ((0, 0), (30, 0), (32, 0), (45, 0.81), (60, 1.70), (100, 3.81), (200, 7.83)):
        weight = h["most"] * -math.expm1(-h["density"] * max(depth - h["start"], 0))
        require(round(weight * 100, 2) == percent, f"Unexpected weight at {depth} m")


def archive(files):
    stream = BytesIO()
    with zipfile.ZipFile(stream, "w") as out:
        for path, data in files.items():
            entry = zipfile.ZipInfo(path, (2026, 12, 30, 0, 0, 0))
            entry.create_system = 3
            entry.external_attr = 0o100644 << 16
            out.writestr(entry, data, compress_type=zipfile.ZIP_DEFLATED, compresslevel=9)
    with zipfile.ZipFile(stream) as z:
        require(z.testzip() is None and z.namelist() == list(files), "Invalid ZIP directory")
        require(all(z.read(name) == data for name, data in files.items()), "ZIP differs from source")
    return stream.getvalue()


def package():
    mod = {name: (SOURCE / name).read_bytes() for name in ("mod.toml", LOOK, "README.md")}
    validate_mod(mod)
    paths = ["experimental/dialogue/KJK-LICENSE.txt"]
    paths += ["experimental/grass/" + name for name in (
        "README.md", KIT + ".patch", "verify_patch.py", DEMO, "test-grass.cjs")]
    paths += ["testing/dantooine/" + name for name in CHECKS]
    kit = {KIT + "/README.md": INTRO.encode()}
    kit.update({KIT + "/" + path: (ROOT / path).read_bytes() for path in paths})
    result = {HAZE: archive(mod), KIT + ".zip": archive(kit), DEMO: (HERE / DEMO).read_bytes()}
    sums = "".join(f"{sha256(data).hexdigest()}  {name}\n" for name, data in result.items())
    result["SHA256SUMS"] = sums.encode("ascii")
    return result


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("--verify", action="store_true", help="compare without writing")
    verify = cli.parse_args().verify
    files = package()
    if not verify:
        OUT.mkdir(exist_ok=True, parents=True)
    for name, data in files.items():
        if verify:
            require((OUT / name).read_bytes() == data, f"Mismatch: {name}")
        else:
            (OUT / name).write_bytes(data)
    print(files["SHA256SUMS"].decode("ascii"), end="")
