"""Test local KJK mod inspection and resource lookup without launching a game."""
import argparse
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import zipfile

HERE = Path(__file__).resolve().parent


def fixture(mod):
    from fixture import make_sources
    from integrate import build, verify

    print(build(make_sources(mod.parent / "sources"), mod))
    print(verify(mod))


def check(kjk, folder, archive):
    with tempfile.TemporaryDirectory(prefix="spire-kjk-") as temp:
        project = Path(temp)
        src = project / "src"
        src.mkdir()
        shutil.copyfile(HERE / "probe.rs", src / "main.rs")
        shutil.copyfile(kjk / "Cargo.lock", project / "Cargo.lock")
        manifest = ('[workspace]\n[package]\nname = "spire_probe"\nversion = "0.1.0"\n'
                    'edition = "2024"\n[dependencies]\n')
        for dep in ("vfs", "mod_manager", "fmt_odyssey"):
            path = json.dumps((kjk / "crates" / dep).as_posix(), ensure_ascii=False)
            manifest += f"{dep} = {{ path = {path} }}\n"
        (project / "Cargo.toml").write_text(manifest, encoding="utf-8")
        if folder is None:
            folder = project / "test-pack"
            fixture(folder)
        if archive is None:
            archive = project / "probe.zip"
            with zipfile.ZipFile(archive, "x", compression=zipfile.ZIP_DEFLATED) as z:
                for f in sorted(folder.rglob("*")):
                    if f.is_symlink():
                        raise ValueError(f"Unexpected symlink {f.name}")
                    if f.is_file():
                        z.write(f, f.relative_to(folder).as_posix())
        env = os.environ.copy()
        env.setdefault("CARGO_TARGET_DIR", str(kjk / "target/spire_validation"))
        env.setdefault("CARGO_PROFILE_DEV_DEBUG", "0")
        output = subprocess.check_output(
            ["cargo", "run", "--quiet", "--offline", "--manifest-path",
             str(project / "Cargo.toml"), "--", str(project), str(folder), str(archive)],
            env=env, cwd=kjk, text=True)
        if output.count("PASS ") != 2:
            raise RuntimeError("Missing import or resolution result")
        print(output, end="")


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("kjk", type=Path, help="Local KJK 0.26.1 sources with Cargo dependencies cached")
    cli.add_argument("mod", nargs="?", type=Path, help="Local mod folder with Override/ (default: synthetic test)")
    cli.add_argument("--zip", type=Path, help="Corresponding KJK ZIP, otherwise built in a temporary directory")
    args = cli.parse_args()
    if args.zip and not args.mod:
        cli.error("--zip requires a mod folder")
    check(*(p.expanduser().resolve(strict=True) if p else None for p in (args.kjk, args.mod, args.zip)))
