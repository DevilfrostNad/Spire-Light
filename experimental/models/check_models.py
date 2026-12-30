"""Run the patched Rust mesh code with KJK types and rebuild the offline comparison."""
import argparse
import base64
import gzip
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile

import bust
import prepare

HERE = Path(__file__).resolve().parent
PAGE = HERE / "Spire-Light-Models.html"


def check(root, *, write=False, preview=None):
    # Fail before running Cargo on a mismatched Spire Light revision.
    prepare.snapshot(root, prepare.patch_data("models")[2])
    rust = root / "crates/game/src/viewer/spire_models.rs"
    asset = root / "crates/asset_odyssey"
    manifest = f"""[workspace]
[package]
name = "spire_checks"
version = "0.1.0"
edition = "2024"
[dependencies]
glam = "=0.33.11"
serde_json = "=1.0.157"
asset_odyssey = {{ path = {json.dumps(asset.as_posix(), ensure_ascii=False)} }}
"""
    with tempfile.TemporaryDirectory(prefix="spire-models-") as work:
        project = Path(work)
        src = project / "src"
        src.mkdir()
        (project / "Cargo.toml").write_text(manifest, encoding="utf-8")
        shutil.copyfile(root / "Cargo.lock", project / "Cargo.lock")
        shutil.copyfile(HERE / "check_models.rs", src / "main.rs")
        (src / "spire_models.rs").write_bytes(
            rust.read_bytes() + b"\n" + (HERE / "verify_edges.rs").read_bytes()
        )
        env = os.environ.copy()
        env.setdefault("CARGO_TARGET_DIR", str(root / "target/spire_validation"))
        env.setdefault("CARGO_PROFILE_DEV_DEBUG", "0")
        original = json.dumps({"parts": bust.parts}, separators=(",", ":")).encode()
        raw = subprocess.check_output(
            ["cargo", "run", "--offline", "--quiet", "--manifest-path", str(project / "Cargo.toml")],
            cwd=root, env=env, input=original,
        )
        if preview:
            data = project / "geometry.json"
            data.write_bytes(raw)
            subprocess.run(["node", str(HERE / "render.cjs"), str(data), str(preview)], check=True)
    model = json.loads(raw)
    before = sum(len(p["indices"]) for p in model["parts"]) // 3
    after = sum(len(p.get("after", p)["indices"]) for p in model["parts"]) // 3
    prepare.require((before, after) == (6916, 15500), f"Unexpected triangles {before} / {after}")
    print(f"Test portrait, triangles {before} -> {after}")
    template = (HERE / "viewer.html").read_bytes()
    marker = b"__MODEL__"
    prepare.require(template.count(marker) == 1, "Missing or duplicate placeholder")
    if write:
        PAGE.write_bytes(template.replace(marker, base64.b64encode(gzip.compress(raw, mtime=0))))
    # Compare decoded streams so the local zlib version cannot cause a false mismatch.
    start, end = template.split(marker)
    page = PAGE.read_bytes()
    prepare.require(page.startswith(start) and page.endswith(end), "Viewer code mismatch")
    data = gzip.decompress(base64.b64decode(page[len(start):-len(end)], validate=True))
    prepare.require(json.loads(data) == model, "Embedded geometry differs from Rust")
    print("Embedded comparison matches the patched Rust code.")


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("kjk", type=Path, help="Patched KJK 0.26.1 checkout")
    cli.add_argument("--write", action="store_true", help="Regenerate the HTML instead of only testing")
    cli.add_argument("--preview", type=Path, help="Write an optional PNG via Node.js and sharp")
    args = cli.parse_args()
    check(args.kjk.expanduser().resolve(strict=True), write=args.write, preview=args.preview)
