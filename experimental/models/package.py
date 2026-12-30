"""Reproduce the two 0.7.0 engine options in one archive and the offline HTML."""
import argparse
from hashlib import sha256
from io import BytesIO
from pathlib import Path
import zipfile

from prepare import patch_data

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
OUT = ROOT / "dist/0.7.0"
KIT = "Spire-Light-Models-K1-0.7.0"
DEMO = "Spire-Light-Models.html"
INTRO = """# Spire Light 0.7.0 · Геометрия персонажей

[Сборка, включение и откат](experimental/models/README.md) · [Интерактивная 3D-модель](experimental/models/Spire-Light-Models.html) · [Проверка на «Эндар Спайр»](testing/models/README.md) · [Результаты испытаний](experimental/models/VALIDATION.md)

Для KOTOR I на KJK 0.26.1 выбери один вариант и пересобери клиент.

- `models` добавляет обработку лиц, закреплённых волос и стандартной одежды. Подходит для обновления поверх общего патча 0.6.0.
- `all` объединяет модели с объёмным светом, водой, травой и улучшениями диалогов. Нужна чистая копия исходников.

В папке `experimental/models` скрипт `build.py` загружает исходники KJK и запускает сборку. Для уже скачанного кода есть `prepare.py`. Перед запуском нового клиента задай `KJK_SPIRE_MODELS=on`. По умолчанию обработка моделей выключена.

Для просмотра тестового бюста открой HTML в браузере. В архиве нет игровых ресурсов и готовых исполняемых файлов. [Лицензия на фрагменты KJK](experimental/dialogue/KJK-LICENSE.txt).
"""
MODELS = (
    "README.md", "VALIDATION.md", "Spire-Light-Engine-K1-0.7.0.patch", KIT + ".patch", DEMO,
    "build.py", "prepare.py", "test_prepare.py", "check_models.py", "check_models.rs",
    "verify_edges.rs", "bust.py", "render.cjs", "viewer.html", "test-models.cjs",
)
CHECKS = ("README.md", "models_check.py", "test_models_check.py")


def package():
    for mode in ("models", "all"):
        patch_data(mode)
    paths = ["experimental/dialogue/KJK-LICENSE.txt"]
    paths += ["experimental/models/" + p for p in MODELS]
    paths += ["testing/models/" + p for p in CHECKS]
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
