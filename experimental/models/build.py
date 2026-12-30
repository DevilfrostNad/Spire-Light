#!/usr/bin/env python3
"""Clone KJK 0.26.1 in a new directory, apply Spire Light 0.7.0 and build the launcher."""
import argparse
import os
from pathlib import Path
import shutil
import subprocess
import sys

import prepare

SOURCE = "https://github.com/kjk-engine/kjk.git"
TAG = "v0.26.1"
COMMIT = "5a13aa7ed31306242c46bd0d2c51ba545148d944"


def build(destination, mode):
    dest = destination.expanduser().absolute()
    prepare.require(not dest.is_symlink() and not dest.exists(),
                    f"Выбери новую папку. Этот путь уже занят. {dest}")
    prepare.require(dest.parent.is_dir(), f"Нет родительской папки {dest.parent}")
    for program in ("git", "cargo", "rustc"):
        prepare.require(shutil.which(program), f"Не найдена команда {program}.")
    prepare.patch_data(mode)
    dest.mkdir()
    dest = dest.resolve()
    # Keep HEAD detached. Verify the commit before checking out or building any source.
    subprocess.run(["git", "clone", "--no-checkout", "--depth", "1",
                    "--single-branch", "--branch", TAG, SOURCE, str(dest)], check=True)
    revision = prepare.git(dest, "rev-parse", "HEAD").decode().strip()
    prepare.require(revision == COMMIT, f"Другая ревизия KJK {revision}. Сборка остановлена.")
    subprocess.run(["git", "-C", str(dest), "checkout", "--detach", COMMIT], check=True)
    prepare.run(dest, mode, "apply")
    output = dest / "target"
    subprocess.run(["cargo", "build", "--release", "--locked", "-p", "launcher",
                    "--bin", "kjk", "--target-dir", str(output)], cwd=dest, check=True)
    client = output / "release" / ("kjk.exe" if os.name == "nt" else "kjk")
    prepare.require(client.is_file(), f"Клиент не найден по ожидаемому пути {client}")
    print(f"Готово. Запусти {client}")
    print("По умолчанию правка моделей выключена. Перед запуском задай KJK_SPIRE_MODELS "
          "одним из значений off, on, face, hair или cloth.")


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    cli.add_argument("destination", type=Path, help="новый каталог вне папки игры")
    cli.add_argument("--mode", choices=prepare.PATCHES, required=True,
                     help="models — только модели, all — все правки движка")
    args = cli.parse_args()
    try:
        build(args.destination, args.mode)
    except (OSError, ValueError, subprocess.CalledProcessError) as exc:
        sys.exit(f"Сборка прервана. {exc}")
