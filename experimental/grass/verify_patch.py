#!/usr/bin/env python3
"""Check the grass patch on a temporary copy of the exact KJK source files."""
import argparse
from pathlib import Path
import re
import subprocess
import sys
import tempfile


PATCH = Path(__file__).resolve().with_name("Spire-Light-Grass-K1-0.4.0.patch")
ORIGINAL = {
    "crates/game_grass/src/lib.rs": "dd88e5bd23c185b9f37bcd5ab1a1f42a9a45df72",
    "crates/game_grass/src/grass.wesl": "15737f7b7f231ad87c7aedf497c948c1275e146b",
}
PATHS = set(ORIGINAL)


def require(test, why):
    if not test:
        raise ValueError(why)


def git(where, *options):
    r = subprocess.run(["git", "-C", str(where), *options], check=False, capture_output=True,
                       encoding="utf-8", errors="replace")
    require(r.returncode == 0, r.stderr.strip() or "Ошибка Git")
    return r.stdout.strip()


def verify(source):
    raw = PATCH.read_text(encoding="utf-8")
    before, after = {}, {}
    for part in raw.split("diff --git ")[1:]:
        a, b = part.splitlines()[0].split()
        path = a[2:]
        require(path in PATHS and a == "a/" + path and b == "b/" + path and path not in after,
                "Неожиданный файл в патче.")
        ids = re.search(r"^index ([a-f0-9]{40})\.\.([a-f0-9]{40})", part, re.M)
        require(ids, f"Нет полных идентификаторов для {path}")
        require(ids[1] == ORIGINAL[path], f"Не совпала ревизия KJK для {path}")
        before[path] = ids[1]
        after[path] = ids[2]
    require(set(after) == PATHS, "Состав патча не совпал.")
    with tempfile.TemporaryDirectory(prefix="spire-kjk-") as directory:
        root = Path(directory)
        git(root, "init", "--quiet")
        for path in sorted(before):
            file = source / path
            require(file.is_file() and not file.is_symlink(), f"Нет файла {path}")
            target = root / path
            target.parent.mkdir(exist_ok=True, parents=True)
            target.write_bytes(file.read_bytes().replace(b"\r\n", b"\n"))

        def check(expected):
            actual = {f.relative_to(root).as_posix() for f in (root / "crates").rglob("*") if f.is_file()}
            require(actual == set(expected), "Не совпал список файлов.")
            for path, want in expected.items():
                got = git(root, "hash-object", "--no-filters", path)
                require(got == want, f"Версия файла не совпала с ожидаемой. {path}")

        check(before)
        print("OK  KJK 0.26.1 / 2 original files")
        patch = root / "patch.diff"
        patch.write_bytes(raw.encode("utf-8"))
        args = ["apply", "--whitespace=error-all"]
        git(root, *args, "--check", patch.name)
        git(root, *args, patch.name)
        check(after)
        print("OK  2 patched files")
        git(root, *args, "--reverse", "--check", patch.name)
        git(root, *args, "--reverse", patch.name)
        check(before)
        print("OK  rollback / 2 original files")


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("kjk", type=Path, help="корень чистой копии исходников KJK")
    try:
        verify(cli.parse_args().kjk.expanduser().resolve())
    except (ValueError, OSError) as exc:
        sys.exit(f"Проверка прервана. {exc}")
