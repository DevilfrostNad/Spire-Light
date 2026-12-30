"""Run KJK's patched light selection, late cull and uniform tests without linking the client."""
import argparse
import os
from pathlib import Path
import shutil
import subprocess
import tempfile


HERE = Path(__file__).resolve().parent
DEMO = """
console.log = () => {};
const {lights, model} = require('./test-volumetrics.cjs');
const ids = new Map(lights.map((l,i) => [l.id,i]));
const lines = lights.map(l => [l.x,l.z,l.r,l.rgb[0]].join(' '));
for (const budget of [10,16]) {
    for (let angle=0; angle<=180; angle++) {
        const {left,right} = model(angle, budget);
        for (const s of [left,right]) {
            lines.push([s.count,...s.slots.map(v => ids.get(v.id))].join(' '));
        }
    }
}
process.stdout.write(lines.join('\\n'));
"""


def selection_tests(root, demo, scatter, plot):
    folder = root / "crates/game_render/src"
    text = (folder / "volumetrics.rs").read_text(encoding="utf-8")

    def section(start, end):
        a = text.index(start)
        return text[a:text.index(end, a)]

    # Copy the functions verbatim, omitting only the Bevy app/plugin declarations.
    rust = "\n".join((
        "use glam::{Mat4, Vec3, Vec4, UVec4};",
        "use std::sync::OnceLock;",
        "mod spire;",
        section("const MAX_LIGHTS:", "/// Fitted lights"),
        section("#[derive(Clone, Copy, Default, Debug)]\npub(crate) struct VolLight", "/// Extracted frame"),
        section("pub(crate) struct VolumetricState", "// Most frames have one view."),
        section("fn write_words(", "type VolumetricsView ="),
    ))
    with tempfile.TemporaryDirectory(prefix="spire-volume-tests-") as work:
        project = Path(work)
        (project / "src").mkdir()
        if demo or scatter:
            data = subprocess.check_output(["node", "-e", DEMO], cwd=HERE)
            (project / "src/demo.txt").write_bytes(data)
            shutil.copyfile(HERE / "demo_check.rs", project / "src/demo_check.rs")
            rust += "\nmod demo_check;\n"
        (project / "src/lib.rs").write_text(rust, encoding="utf-8")
        shutil.copyfile(folder / "volumetrics/spire.rs", project / "src/spire.rs")
        shutil.copyfile(root / "Cargo.lock", project / "Cargo.lock")
        manifest = """[workspace]
[package]
name = "spire_selection"
edition = "2024"
version = "0.1.0"
[dependencies]
glam = "=0.33.11"
"""
        (project / "Cargo.toml").write_text(manifest, encoding="utf-8")
        env = os.environ.copy()
        env.setdefault("CARGO_TARGET_DIR", str(root / "target/spire_validation"))
        env.setdefault("CARGO_PROFILE_DEV_DEBUG", "0")
        subprocess.run(["cargo", "test", "--offline", "--lib", "--manifest-path",
                        str(project / "Cargo.toml"), "--", "--nocapture", "--test-threads=1"],
                       cwd=root, env=env, check=True)
        if scatter:
            from check_scatter import check
            check(folder / "volumetrics.wesl", project)
            if plot:
                subprocess.run(["node", str(HERE / "plot.cjs"), str(project), str(plot)],
                               check=True)


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("kjk", type=Path, help="Patched KJK 0.26.1 sources")
    cli.add_argument("--demo", action="store_true", help="compare Rust with the offline model via Node.js")
    cli.add_argument("--scatter", action="store_true", help="also run KJK local scattering via wgpu")
    cli.add_argument("--plot", type=Path, help="write a new PNG chart, requires Node.js and sharp")
    args = cli.parse_args()
    selection_tests(args.kjk.expanduser().resolve(strict=True), args.demo, args.scatter or bool(args.plot), args.plot)
