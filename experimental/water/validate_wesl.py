"""Link KJK WESL variants with its Bevy shader cache, then validate them with Naga."""
import argparse
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile

HERE = Path(__file__).resolve().parent


def main():
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("kjk", type=Path, help="Patched KJK 0.26.1 source tree")
    cli.add_argument("--mode", choices=("water", "all"), default="water")
    cli.add_argument("--edges", action="store_true", help="Also test the optional Spire edge filters")
    args = cli.parse_args()
    root = args.kjk.expanduser().resolve(strict=True)
    rustc = subprocess.check_output(["rustc", "-vV"], text=True, cwd=root).splitlines()
    host = next(line.split(": ")[1] for line in rustc if line.startswith("host: "))
    # Rely on the dependencies prepared by cargo check. Never touch KJK's lockfile.
    metadata = subprocess.check_output(
        ["cargo", "metadata", "--offline", "--locked", "--format-version", "1",
         "--filter-platform", host], cwd=root)
    core, = (Path(p["manifest_path"]).parent / "src"
             for p in json.loads(metadata)["packages"]
             if p["name"] == "bevy_core_pipeline" and p["version"] == "0.20.1")
    shader = json.dumps((root / "third_party/bevy_shader").as_posix(), ensure_ascii=False)
    with tempfile.TemporaryDirectory(prefix="spire-shaders-") as work:
        project = Path(work)
        (project / "src").mkdir()
        shutil.copyfile(HERE / "validate_wesl.rs", project / "src/main.rs")
        shutil.copyfile(root / "Cargo.lock", project / "Cargo.lock")
        manifest = f"""[workspace]
[package]
name = "water_probe"
edition = "2024"
version = "0.1.0"
[dependencies]
bevy_shader = {{ path = {shader}, default-features = false }}
bevy_asset = "=0.20.1"
wesl = "=0.6.0"
naga = {{ version = "=30.0.1", features = ["wgsl-in"] }}
"""
        (project / "Cargo.toml").write_text(manifest, encoding="utf-8")
        env = os.environ.copy()
        env.setdefault("CARGO_PROFILE_DEV_DEBUG", "0")
        env.setdefault("CARGO_TARGET_DIR", str(root / "target/spire_validation"))
        subprocess.run(["cargo", "run", "--manifest-path", str(project / "Cargo.toml"),
                        "--offline", "--", str(root), str(core), args.mode,
                        *(["edges"] if args.edges else [])],
                       check=True, cwd=root, env=env)


if __name__ == "__main__":
    main()
