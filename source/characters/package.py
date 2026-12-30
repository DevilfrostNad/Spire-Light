"""Package the installer from an explicit list. Never include a user's assets."""
import argparse
from hashlib import sha256
from io import BytesIO
from pathlib import Path
import zipfile

from integrate import KIT_VERSION as VERSION

ROOT = Path(__file__).resolve().parents[2]
OUT = ROOT / "dist" / VERSION
KIT = f"Spire-Light-Characters-K1-{VERSION}"
INTRO = f"""# Spire Light {VERSION} · Модели сообщества

**Windows** · Установи Python 3.11+ с Tcl/Tk, распакуй весь ZIP и открой **Start-Windows.cmd**. В Linux или macOS запусти `python3 -B source/characters/window.py`.

1. Выбери один или несколько источников. Имена авторов в окне открывают страницы модов для KOTOR I. Модели и текстуры скачиваются отдельно.
2. Укажи локальные папки или ZIP. Архивы 7z и RAR заранее распакуй. Нажми **Проверить**, затем **Собрать**. Папка результата должна быть новой.
3. Нажми **Добавить в KJK…** и укажи свой kjk.exe. Проверь комплект в меню **Mods** профиля K1.

Для локального набора брони, оружия и дроидов открой терминал в папке `source/characters` и используй `integrate.py --gear`. Проверить готовый комплект лаунчера можно командой `py -3 -B integrate.py --out "D:\\Mods\\MyPack" --verify`. Подставь путь к своей папке.

Этот ZIP содержит инструменты. В KJK добавляется только собранная папка. Обычные замены моделей работают с KJK 0.26.1. Для пользовательских масок `*_slp.tga` нужны Spire Light Engine 1.1.0, `KJK_SPIRE_PORTRAITS=on`, Enhanced и PBR. Маски и игровые файлы в ZIP не входят. Внешность персонажей в игре ещё предстоит проверить.

[Выбор модов, конфликты и откат](source/characters/README.md) · [Результаты испытаний](source/characters/VALIDATION.md) · [Сравнение в игре](testing/characters/README.md)
"""
SOURCE = ("README.md", "VALIDATION.md", "integrate.py", "window.py", "fixture.py", "probe.rs",
          "check_kjk.py", "test_integrate.py", "test_window.py")
TESTING = ("README.md", "characters_check.py", "test_characters_check.py")


def package():
    launcher = (ROOT / "source/characters/Start-Windows.cmd").read_text(encoding="ascii")
    files = {"README.md": INTRO.encode(), "Start-Windows.cmd": launcher.replace("\n", "\r\n").encode()}
    for prefix, names in (("source/characters/", SOURCE), ("testing/characters/", TESTING)):
        for name in names:
            files[prefix + name] = (ROOT / prefix / name).read_bytes()
    stream = BytesIO()
    with zipfile.ZipFile(stream, "w") as archive:
        for path, data in files.items():
            entry = zipfile.ZipInfo(KIT + "/" + path, (2026, 12, 30, 0, 0, 0))
            entry.create_system = 3
            entry.external_attr = 0o100644 << 16
            archive.writestr(entry, data, compress_type=zipfile.ZIP_DEFLATED, compresslevel=9)
    with zipfile.ZipFile(stream) as archive:
        if archive.testzip() is not None or len(archive.namelist()) != len(files) or any(
                archive.read(KIT + "/" + path) != data for path, data in files.items()):
            raise ValueError("ZIP verification failed")
    blob = stream.getvalue()
    name = KIT + ".zip"
    return {name: blob, "SHA256SUMS": f"{sha256(blob).hexdigest()}  {name}\n".encode()}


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
