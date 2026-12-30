"""Run the actual patched geometry pass on synthetic data."""
import argparse
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile

HERE = Path(__file__).resolve().parent


def rust(root):
    # Reuse the existing model lab's synthetic MeshIr and SkinIr constructors.
    fixture = (HERE.parent / "models/check_models.rs").read_text(encoding="utf-8")
    program = fixture[:fixture.index("fn run(")] + (HERE / "checks.rs").read_text(encoding="utf-8")
    with tempfile.TemporaryDirectory(prefix="spire-detail-") as work:
        project = Path(work)
        manifest = '''[workspace]
[package]
name = "detail_check"
version = "0.1.0"
edition = "2024"
[dependencies]
glam = "=0.33.11"
serde_json = "=1.0.157"
'''
        for name in ("asset_odyssey", "vfs"):
            path = json.dumps((root / "crates" / name).as_posix())
            manifest += f"{name} = {{ path = {path} }}\n"
        (project / "Cargo.toml").write_text(manifest, encoding="utf-8")
        shutil.copyfile(root / "Cargo.lock", project / "Cargo.lock")
        src = project / "src"
        src.mkdir()
        (src / "main.rs").write_text("#![allow(dead_code, unused_imports)]\n" + program, encoding="utf-8")
        shutil.copyfile(root / "crates/game/src/viewer/spire_models.rs", src / "spire_models.rs")
        env = os.environ.copy()
        env.setdefault("CARGO_TARGET_DIR", str(project / "target"))
        env.setdefault("CARGO_PROFILE_DEV_DEBUG", "0")

        keys = ["people","armor","weapons","droids"]
        values = [(",".join(key for i, key in enumerate(keys) if mask & (1 << i)) or "off", mask)
                  for mask in range(16)]
        values.extend((value, 0) for value in (None, "", "on", "People", "armor,people,armor",
                                              "armor,off", "weapons,unknown", "droids,"))
        for value, expected in values:
            env.pop("KJK_SPIRE_DETAIL", None)
            if value is not None:
                env["KJK_SPIRE_DETAIL"] = value
            subprocess.run(["cargo", "run", "--offline", "--quiet", "--manifest-path",
                            str(project / "Cargo.toml"), "--", str(expected)],
                           cwd=root, env=env, check=True)
    print(f"Rust geometry checks passed for {len(values)} configurations")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("source", type=Path, help="Patched KJK checkout")
    rust(parser.parse_args().source.resolve())
