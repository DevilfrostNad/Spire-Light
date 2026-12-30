"""Reproduce the two 0.5.0 engine options in one archive and the offline HTML."""
import argparse
from hashlib import sha256
from io import BytesIO
from pathlib import Path
import zipfile

from prepare import patch_data

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
OUT = ROOT / "dist/0.5.0"
KIT = "Spire-Light-Water-K1-0.5.0"
DEMO = "Spire-Light-Water.html"
INTRO = """# Spire Light 0.5.0 · Океан

Внутри два варианта для исходников KJK 0.26.1. Выбери один. Для установки нужна пересборка KJK с патчем.

- **water** изменяет только отражения океана на Манаане и Лехоне.
- **all** объединяет воду с освещением диалогов, сменой камеры и дальностью травы на Дантуине.

[Установка и откат](experimental/water/README.md) · [Интерактивная иллюстрация](experimental/water/Spire-Light-Water.html) · [Проверка в игре](testing/water/README.md) · [Результаты тестов](experimental/water/VALIDATION.md)

Из папки experimental/water можно запустить build.py. Он скачает исходники KJK, сверит ревизию и соберёт клиент. Если исходники уже есть, используй prepare.py. Через Mods можно установить [Эндар Спайр и дымку Дантуина](https://github.com/DevilfrostNad/Spire-Light/tree/main/dist).

В комплекте нет исполняемых файлов KJK или ресурсов KOTOR I. [Лицензия на фрагменты KJK](experimental/dialogue/KJK-LICENSE.txt).
"""
WATER = (
    "README.md", "VALIDATION.md", "Spire-Light-Engine-K1-0.5.0.patch", KIT + ".patch", DEMO,
    "build.py", "prepare.py", "test_prepare.py", "test-water.cjs", "check_shader.py",
    "validate_wesl.py", "validate_wesl.rs",
)
CHECKS = ("README.md", "water_check.py", "test_water_check.py", "compare.html", "test-compare.cjs")


def package():
    for mode in ("water", "all"):
        patch_data(mode)
    paths = ["experimental/dialogue/KJK-LICENSE.txt"]
    paths += ["experimental/water/" + p for p in WATER]
    paths += ["testing/water/" + p for p in CHECKS]
    files = {KIT + "/README.md": INTRO.encode()}
    files.update({KIT + "/" + p: (ROOT / p).read_bytes() for p in paths})
    stream = BytesIO()
    with zipfile.ZipFile(stream, "w") as archive:
        for path, data in files.items():
            entry = zipfile.ZipInfo(path, (2026, 12, 30, 0, 0, 0))
            entry.create_system = 3
            entry.external_attr = 0o100644 << 16
            archive.writestr(entry, data, compress_type=zipfile.ZIP_DEFLATED, compresslevel=9)
    with zipfile.ZipFile(stream) as archive:
        if archive.testzip() is not None or archive.namelist() != list(files) or any(
                archive.read(path) != data for path, data in files.items()):
            raise ValueError("ZIP verification failed")
    out = {KIT + ".zip": stream.getvalue(), DEMO: (HERE / DEMO).read_bytes()}
    out["SHA256SUMS"] = "".join(f"{sha256(b).hexdigest()}  {p}\n" for p, b in out.items()).encode()
    return out


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("--verify", action="store_true", help="compare all artifacts without writing")
    verify = cli.parse_args().verify
    files = package()
    if not verify:
        OUT.mkdir(exist_ok=True, parents=True)
    for name, blob in files.items():
        output = OUT / name
        if not verify:
            output.write_bytes(blob)
        elif output.read_bytes() != blob:
            raise ValueError(f"{name} differs from source")
    print(files["SHA256SUMS"].decode(), end="")
