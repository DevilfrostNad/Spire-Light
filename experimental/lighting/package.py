"""Reproduce the standalone KJK source patch kit and offline demonstration."""
import hashlib
from pathlib import Path
import zipfile


HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
OUT = ROOT / "dist/0.3.0"
KIT = "Spire-Light-Dialogue-K1-0.3.0"
DEMO = "Spire-Light-Indirect.html"
CONTENTS = (
    "experimental/dialogue/KJK-LICENSE.txt",
    "experimental/lighting/README.md",
    "experimental/lighting/" + DEMO,
    "experimental/lighting/" + KIT + ".patch",
    "experimental/lighting/verify_patch.py",
    "experimental/lighting/test-indirect.cjs",
    "testing/taris/README.md",
    "testing/taris/taris_check.py",
    "testing/taris/test_taris_check.py",
    "testing/taris/compare.html",
    "testing/taris/test-compare.cjs",
)
INTRO = """# Spire Light 0.3.0 · KOTOR I

В архиве экспериментальный патч исходников KJK. Для него нужен клиент собственной сборки. Через меню Mods этот архив не устанавливается.

- [Открыть интерактивную схему без игры](experimental/lighting/Spire-Light-Indirect.html)
- [Проверить и собрать патч KJK](experimental/lighting/README.md)
- [Снять два кадра в кантине Тариса](testing/taris/README.md)
- [Лицензия на фрагменты KJK](experimental/dialogue/KJK-LICENSE.txt)

Исходные файлы игры и исполняемые файлы в комплект не входят.
"""


def package():
    OUT.mkdir(parents=True, exist_ok=True)
    kit, demo = OUT / (KIT + ".zip"), OUT / DEMO
    blobs = {"README.md": INTRO.encode("utf-8")}
    blobs.update({path: (ROOT / path).read_bytes() for path in CONTENTS})
    with zipfile.ZipFile(kit, "w") as archive:
        for path, data in blobs.items():
            entry = zipfile.ZipInfo(KIT + "/" + path, (2026, 12, 30, 0, 0, 0))
            entry.create_system = 3
            entry.external_attr = 0o100644 << 16
            archive.writestr(entry, data, compress_type=zipfile.ZIP_DEFLATED, compresslevel=9)
    with zipfile.ZipFile(kit) as archive:
        if archive.testzip() is not None or any(archive.read(KIT + "/" + path) != data
                                                for path, data in blobs.items()):
            raise RuntimeError("Archive verification failed")
    demo.write_bytes((HERE / DEMO).read_bytes())
    checks = "".join(f"{hashlib.sha256(p.read_bytes()).hexdigest()}  {p.name}\n" for p in (kit, demo))
    (OUT / "SHA256SUMS").write_bytes(checks.encode("ascii"))
    print(checks, end="")


if __name__ == "__main__":
    package()
