#!/usr/bin/env python3
"""Check, apply or revert a Spire Light 0.7.0 patch for KJK 0.26.1. Python 3.11+ and Git."""
import argparse
import hashlib
from pathlib import Path
import re
import subprocess
import sys
import tempfile

HERE = Path(__file__).resolve().parent
PATCHES = {
    "models": ("Spire-Light-Models-K1-0.7.0.patch",
              "2838a219b6f649098f5a2ea30ad73d4c907851a855af0d962b9ed40e07ed5e4e"),
    "all": ("Spire-Light-Engine-K1-0.7.0.patch",
            "8c93e1a88d87ac7e63b5dba6a4c8b67fba409bc9e0c7c9eebcf22a1df4fbc959"),
}
MODEL_FILES = {
    "crates/game/src/play.rs",
    "crates/game/src/viewer.rs",
    "crates/game/src/viewer/spire_models.rs",
}
ZERO = "0" * 40


def require(ok, message):
    if not ok:
        raise ValueError(message)


def git(where, *options, data=None):
    call = subprocess.run(["git", "-C", str(where), *options], input=data, capture_output=True)
    require(not call.returncode, call.stderr.decode(errors="replace").strip() or "Ошибка Git")
    return call.stdout


def patch_data(mode):
    name, expected = PATCHES[mode]
    patch = (HERE / name).read_bytes().replace(b"\r\n", b"\n")
    require(hashlib.sha256(patch).hexdigest() == expected, f"Неверная контрольная сумма {name}.")
    before, after = {}, {}
    for part in patch.decode().split("diff --git ")[1:]:
        a, b = part.splitlines()[0].split()
        path = a[2:]
        require(a == "a/" + path and b == "b/" + path and path not in before
                and re.fullmatch(r"crates/[a-z_]+/src/(?:[a-z_]+/)*[a-z_]+\.(?:rs|wesl)", path),
                f"Неожиданный путь {path}.")
        ids = re.search(r"^index ([a-f0-9]{40})\.\.([a-f0-9]{40})", part, re.M)
        require(ids and ids[2] != ZERO, f"Не найдены идентификаторы Git для {path}.")
        before[path], after[path] = ids[1], ids[2]
    require(MODEL_FILES <= before.keys() and len(before) == (3 if mode == "models" else 20),
            "Неполный патч или неожиданный набор файлов.")
    return patch, before, after


def snapshot(root, hashes):
    data = {}
    for path, want in hashes.items():
        file = root
        for part in Path(path).parts:
            file = file / part
            require(not file.is_symlink() and file.resolve().is_relative_to(root),
                    f"Переход по ссылке запрещён. {path}")
        if want == ZERO:
            require(not file.exists(), f"Файл уже существует. {path}")
            continue
        require(file.is_file(), f"Нет файла {path}. Укажи корень исходников KJK.")
        content = file.read_bytes().replace(b"\r\n", b"\n")
        got = git(root, "hash-object", "--stdin", data=content).decode().strip()
        require(got == want, f"Другая версия или локальные изменения. {path}")
        data[path] = content
    return data


def apply(root, patch, reverse):
    args = ["apply", "--whitespace=error-all"]
    if reverse:
        args.append("--reverse")
    git(root, *args, "--check", "-", data=patch)
    git(root, *args, "-", data=patch)


def run(root, mode, action):
    root = root.expanduser().resolve(strict=True)
    patch, before, after = patch_data(mode)
    reverse = action == "revert"
    start, end = (after, before) if reverse else (before, after)
    original = snapshot(root, start)
    # Test the selected direction and its inverse in a disposable tree first.
    with tempfile.TemporaryDirectory(prefix="spire-models-") as temp:
        scratch = Path(temp).resolve()
        git(scratch, "init", "-q")
        for path, data in original.items():
            dest = scratch / path
            dest.parent.mkdir(parents=True, exist_ok=True)
            dest.write_bytes(data)
        apply(scratch, patch, reverse)
        snapshot(scratch, end)
        apply(scratch, patch, not reverse)
        require(snapshot(scratch, start) == original, "Не совпали данные после отката.")
    print(f"OK  {mode} / {len(start)} paths / dry run + rollback")
    if action == "check":
        return
    require(snapshot(root, start) == original, "Рабочие файлы изменились во время проверки.")
    apply(root, patch, reverse)
    snapshot(root, end)
    print(f"OK  {action} / {mode}")


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    cli.add_argument("kjk", type=Path, help="корень отдельной копии исходников KJK 0.26.1")
    cli.add_argument("--mode", choices=PATCHES, default="models",
                     help="models — только модели (по умолчанию), all — все правки движка")
    actions = cli.add_mutually_exclusive_group()
    actions.add_argument("--apply", dest="action", action="store_const", const="apply")
    actions.add_argument("--revert", dest="action", action="store_const", const="revert")
    cli.set_defaults(action="check")
    args = cli.parse_args()
    try:
        run(args.kjk, args.mode, args.action)
    except (OSError, ValueError) as exc:
        sys.exit(f"Проверка прервана. {exc}")
