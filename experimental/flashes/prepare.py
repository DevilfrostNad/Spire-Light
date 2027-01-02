"""Подготовить локальные варианты KJK_SHADER_DIR для KJK 0.26.1 и Spire Light dev.16."""
import argparse
import hashlib
import os
from pathlib import Path
import stat


HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
SHADING = ROOT / "installer/shading"
LIGHTING = "lighting.wesl"
GUARD = "legacy_blend.wesl"
# KJK 5a13aa7ed31306242c46bd0d2c51ba545148d944, unchanged by dev.16.
SOURCE_SHA = "f415321c20b70ecf1bcab2cf725bb207fdf6155673fbaa8fab4ab08d7d2ec4c7"
GUARD_SHA = "9026d70bc775e394de9dcad36137abc41e5ec9749128862902bd08b5a38d7a7c"
FRAGMENT_SHA = "23243897b2e4cf852c38fc9702e124de9d328ba944ba84092a1964ce865bd8ec"
SOFT_SHA = "01c34da7360c3548f219d90fcd1fab206437f0784d947ba38818909f2340c9a1"


def checked(path, expected):
    st = path.lstat()
    if (not stat.S_ISREG(st.st_mode) or st.st_size > 65536
            or getattr(st, "st_file_attributes", 0) & stat.FILE_ATTRIBUTE_REPARSE_POINT):
        raise ValueError("Нужен обычный файл шейдера.")
    data = path.read_bytes().replace(b"\r\n", b"\n")
    if hashlib.sha256(data).hexdigest() != expected:
        raise ValueError(f"Не совпала SHA-256 файла {path.name}.")
    return data


def variants(kjk, guard):
    source = checked(kjk / "crates/game_render/src" / LIGHTING, SOURCE_SHA)
    fragment = checked(SHADING / "soften.inc.wesl", FRAGMENT_SHA)
    common = {GUARD: checked(SHADING / GUARD, GUARD_SHA)} if guard else {}
    # Share the tested launcher fragment. Only change the one
    # accumulated-light term, leaving HDR background and FSR mask untouched.
    term = b"+ accum,"
    if source.count(term) != 1 or source.count(b"fn legacy_over(") != 1:
        raise ValueError("Не удалось однозначно определить место коррекции.")
    soft = source.replace(term, b"+ spire_soft_flash(accum, trans),") + b"\n" + fragment
    if hashlib.sha256(soft).hexdigest() != SOFT_SHA:
        raise ValueError("Шейдер отличается от проверенного в игре варианта.")
    # Diagnostic only. Dimming *all* legacy light distinguishes a shader
    # that wasn't loaded from a shot without any intense additive peaks.
    probe = source.replace(term, b"+ 0.25 * accum,")
    return {name: {LIGHTING: code, **common}
            for name, code in (("control", source), ("soft", soft), ("probe", probe))}


def prepare(kjk, guard, out=None):
    kjk = kjk.resolve(strict=True)
    folders = variants(kjk, guard)
    if out is not None:
        path = out.absolute()
        if (".." in path.parts or path.parent.resolve(strict=True) != path.parent or os.path.lexists(path)
                or path.is_relative_to(kjk) or path.is_relative_to(ROOT)):
            raise ValueError("Выберите новую папку вне исходных деревьев KJK и Spire Light.")
        path.mkdir()
        for name, files in folders.items():
            folder = path / name
            folder.mkdir()
            for filename, code in files.items():
                with (folder / filename).open("xb") as target:
                    target.write(code)
    return {name: hashlib.sha256(files[LIGHTING]).hexdigest() for name, files in folders.items()}


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    parser.add_argument("--kjk", type=Path, required=True, help="Дерево исходников KJK")
    action = parser.add_mutually_exclusive_group(required=True)
    action.add_argument("--out", type=Path, help="Новая папка для control, soft и probe")
    action.add_argument("--check", action="store_true", help="Только проверить и вывести хеши, без записи")
    parser.add_argument("--guard", action="store_true", help="Добавить строгую защиту слоёв в каждый вариант")
    args = parser.parse_args(argv)
    try:
        hashes = prepare(args.kjk, args.guard, args.out)
    except ValueError as exc:
        parser.error(str(exc))
    except OSError:
        parser.error("Проверьте доступ к исходникам и новой папке.")
    for mode, digest in hashes.items():
        print(f"{digest}  {mode}/{LIGHTING}")
    if args.guard:
        print("Для всех вариантов нужны KJK_LEGACY_BLEND_MERGE=0 и KJK_SPIRE_LAYER_GUARD=on.")
    print("probe предназначен только для проверки загрузки шейдера.")


if __name__ == "__main__":
    main()
