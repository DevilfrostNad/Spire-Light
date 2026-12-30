"""Exercise the installer on temporary copies of unmodified KJK 0.26.1 sources."""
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
    with tempfile.TemporaryDirectory(prefix="spire-install-") as directory:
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
        shader = root / "crates/game_render/src/volumetrics.rs"
        saved = shader.read_bytes()
        shader.write_bytes(saved + b"// local edit\n")
        must_refuse(root, mode, "revert")
        shader.write_bytes(saved)
        prepare.run(root, mode, "revert")
        prepare.require(files(root) == fresh, "Undo failed to restore original files")
        shader.write_bytes(shader.read_bytes() + b"// local edit\n")
        must_refuse(root, mode, "apply")
        shader.unlink()
        target = root / "other.wesl"
        target.write_bytes(original["crates/game_render/src/volumetrics.rs"])
        try:
            shader.symlink_to(target)
        except OSError:
            print("SKIP symlink test on this system")
        else:
            must_refuse(root, mode, "apply")
            prepare.require(shader.is_symlink(), "Symlink was replaced")
    print(f"PASS {mode} dry run, apply, undo, repeat and local edits")


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("clean", type=Path, help="Unmodified KJK source tree")
    args = cli.parse_args()
    for mode in prepare.PATCHES:
        check_installation(args.clean.expanduser().resolve(strict=True), mode)
