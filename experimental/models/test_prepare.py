"""Exercise the Spire Light 0.7.0 installer on temporary copies of KJK 0.26.1 sources."""
import argparse
from hashlib import sha256
from pathlib import Path
import tempfile

import prepare


def files(root):
    return {f.relative_to(root): sha256(f.read_bytes()).digest()
            for f in root.rglob("*") if f.is_file()}


def must_refuse(root, mode, action):
    before = files(root)
    try:
        prepare.run(root, mode, action)
    except ValueError:
        prepare.require(files(root) == before, "Refusal changed the working copy")
        return
    raise AssertionError(f"Unexpected success for {mode} / {action}")


def check_installation(clean, mode):
    original = prepare.snapshot(clean, prepare.patch_data(mode)[1])
    with tempfile.TemporaryDirectory(prefix="spire-models-install-") as directory:
        root = Path(directory).resolve()
        for path, data in original.items():
            path = root / path
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_bytes(data)
        fresh = files(root)
        prepare.run(root, mode, "check")
        prepare.require(files(root) == fresh, "Dry run changed the working copy")
        must_refuse(root, mode, "revert")
        prepare.run(root, mode, "apply")
        must_refuse(root, mode, "apply")
        module = root / "crates/game/src/viewer/spire_models.rs"
        saved = module.read_bytes()
        module.write_bytes(saved + b"// local edit\n")
        must_refuse(root, mode, "revert")
        module.write_bytes(saved)
        prepare.run(root, mode, "revert")
        prepare.require(files(root) == fresh, "Undo failed to restore original files")
        # A previous local file at the new module's path must never be replaced.
        module.parent.mkdir(parents=True, exist_ok=True)
        module.write_bytes(b"// local module\n")
        must_refuse(root, mode, "apply")
        module.unlink()
        viewer = root / "crates/game/src/viewer.rs"
        viewer.write_bytes(viewer.read_bytes() + b"// local edit\n")
        must_refuse(root, mode, "apply")
        viewer.unlink()
        target = root / "other.rs"
        target.write_bytes(original["crates/game/src/viewer.rs"])
        try:
            viewer.symlink_to(target)
        except OSError:
            print("SKIP symlink test on this system")
        else:
            must_refuse(root, mode, "apply")
            prepare.require(viewer.is_symlink(), "Symlink was replaced")
    print(f"PASS {mode} dry run, apply, undo, repeat and local edits")


def check_line_endings(clean, mode):
    original = prepare.snapshot(clean, prepare.patch_data(mode)[1])
    for pattern in ("crlf", "per-file"):
        with tempfile.TemporaryDirectory(prefix="spire-eol-") as directory:
            root = Path(directory).resolve()
            for i, (name, data) in enumerate(original.items()):
                path = root / name
                path.parent.mkdir(parents=True, exist_ok=True)
                lf = data.replace(b"\r\n", b"\n")
                path.write_bytes(lf if pattern == "per-file" and i % 2 else lf.replace(b"\n", b"\r\n"))
            before = files(root)
            prepare.run(root, mode, "apply")
            prepare.run(root, mode, "revert")
            prepare.require(files(root) == before, f"Changed line endings in {pattern} test")
            path = root / next(iter(original))
            path.write_bytes(path.read_bytes().replace(b"\r\n", b"\n", 1))
            must_refuse(root, mode, "apply")
    print(f"PASS {mode} CRLF and per-file endings, refuse mixed lines")


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("clean", type=Path, help="Unmodified KJK source tree")
    args = cli.parse_args()
    for mode in prepare.PATCHES:
        clean = args.clean.expanduser().resolve(strict=True)
        check_installation(clean, mode)
        check_line_endings(clean, mode)
