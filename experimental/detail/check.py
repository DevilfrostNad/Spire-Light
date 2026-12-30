"""Run the actual patched geometry pass on synthetic data."""
import argparse
import base64
import gzip
import runpy
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile

HERE = Path(__file__).resolve().parent


def rust(root, demo=False):
    # Reuse the existing model lab's synthetic MeshIr and SkinIr constructors.
    fixture = (HERE.parent / "models/check_models.rs").read_text(encoding="utf-8")
    program = fixture[:fixture.index("fn main()")]
    for name in ("checks.rs", "sample.rs"):
        program += (HERE / name).read_text(encoding="utf-8")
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
        # Test-only assertion at the commit point of each pass. Check both
        # sides of every split edge and the exact inserted skin/UV records.
        rust = (root / "crates/game/src/viewer/spire_models.rs").read_text(encoding="utf-8")
        anchor = "    *mesh = result;"
        assert rust.count(anchor) == 1
        rust = rust.replace(anchor, """    let mut offset = 0.0;
    verify_edges(mesh, &result, &mut offset);
    assert!(offset <= cap + 1e-6);
""" + anchor)
        rust += (HERE.parent / "models/verify_edges.rs").read_text(encoding="utf-8")
        (src / "spire_models.rs").write_text(rust, encoding="utf-8")
        env = os.environ.copy()
        env.setdefault("CARGO_TARGET_DIR", str(project / "target"))
        env.setdefault("CARGO_PROFILE_DEV_DEBUG", "0")

        keys = ["people", "armor", "weapons", "droids"]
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
        models = HERE.parent / "models"
        source = runpy.run_path(str(models / "bust.py"))["parts"]
        env["KJK_SPIRE_DETAIL"] = "people"
        raw = subprocess.check_output(["cargo", "run", "--offline", "--quiet", "--manifest-path",
                                      str(project / "Cargo.toml"), "--", "sample"], cwd=root,
                                     input=json.dumps({"parts": source}).encode(), env=env)
        parts = json.loads(raw)["parts"]
        totals = [sum(len(p.get(field, p)["indices"]) for p in parts) // 3
                  for field in ("before", "after")]
        print("Synthetic triangles, original and detail", totals)
        if demo:
            page = (models / "viewer.html").read_text(encoding="utf-8")
            page = page.replace("Эндар Спайр · 3D", "1.5 Preview 1 · 3D").replace(
                "Эндар Спайр · Геометрия персонажа", "1.5 · Геометрия персонажа")
            page = page.replace("<strong>До</strong>", "<strong>Исходная</strong>").replace(
                "<strong>После</strong>", "<strong>Детализация</strong>")
            data = base64.b64encode(gzip.compress(raw, mtime=0)).decode("ascii")
            (HERE / "Spire-Light-Detail.html").write_bytes(page.replace("__MODEL__", data).encode())
    print(f"Rust geometry checks passed for {len(values)} configurations")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("source", type=Path, help="Patched KJK checkout")
    parser.add_argument("--demo", action="store_true", help="Build the offline synthetic viewer")
    args = parser.parse_args()
    rust(args.source.resolve(), args.demo)
