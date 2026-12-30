"""Reproduce the two 0.6.0 engine options in one archive and the offline HTML."""
import argparse
from hashlib import sha256
from io import BytesIO
from pathlib import Path
import zipfile

from prepare import patch_data

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
OUT = ROOT / "dist/0.6.0"
KIT = "Spire-Light-Volumetrics-K1-0.6.0"
DEMO = "Spire-Light-Volumetrics.html"
INTRO = """# Spire Light 0.6.0 · Объёмный свет

[Сборка и откат](experimental/volumetrics/README.md) · [Интерактивная схема](experimental/volumetrics/Spire-Light-Volumetrics.html) · [Проверка в игре](testing/volumetrics/README.md) · [Результаты испытаний](experimental/volumetrics/VALIDATION.md)

Для KOTOR I на KJK 0.26.1 выбери один вариант и пересобери клиент.

- `volume` добавляет только отбор источников объёмного света. Этот вариант можно установить и поверх общего патча 0.5.0.
- `all` объединяет новую правку с водой, травой, освещением лиц и сменой планов в диалогах. Нужна чистая копия исходников.

В папке `experimental/volumetrics` скрипт `build.py` загружает исходники KJK и запускает сборку. Для уже скачанного кода есть `prepare.py`. Моды для [«Эндар Спайр» и дымки Дантуина](https://github.com/DevilfrostNad/Spire-Light/tree/main/dist) устанавливаются через Mods отдельно.

Исполняемых файлов и игровых ресурсов в архиве нет. [Лицензия на фрагменты KJK](experimental/dialogue/KJK-LICENSE.txt).
"""
VOLUME = (
    "README.md", "VALIDATION.md", "Spire-Light-Engine-K1-0.6.0.patch", KIT + ".patch", DEMO,
    "build.py", "prepare.py", "test_prepare.py", "test-volumetrics.cjs",
    "check_selection.py", "demo_check.rs", "check_scatter.py", "plot.cjs",
    "validate_wesl.py", "validate_wesl.rs",
)
CHECKS = ("README.md", "volumetrics_check.py", "test_volumetrics_check.py", "compare.html", "test-compare.cjs")


def package():
    for mode in ("volume", "all"):
        patch_data(mode)
    paths = ["experimental/dialogue/KJK-LICENSE.txt"]
    paths += ["experimental/volumetrics/" + p for p in VOLUME]
    paths += ["testing/volumetrics/" + p for p in CHECKS]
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
