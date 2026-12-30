"""Run the actual patched material selector and shader arithmetic on synthetic data."""
import argparse
from array import array
import json
import math
import os
from pathlib import Path
import shutil
import subprocess
import tempfile

HERE = Path(__file__).resolve().parent


def rust(root):
    # Reuse the existing model lab's synthetic MeshIr and SkinIr constructors.
    fixture = (HERE.parent / "models/check_models.rs").read_text(encoding="utf-8")
    viewer = (root / "crates/game/src/viewer.rs").read_text(encoding="utf-8")
    gate = viewer[viewer.index("pub struct WornEnvMap"):viewer.index("impl Placed {")]
    program = fixture[:fixture.index("fn run(")] + gate + """
use vfs::Game;
use std::sync::LazyLock;
fn main() {
    let on = std::env::args().nth(1).unwrap() == "on";
    let (mut body, mut head) = pair();
    let actor = WornEnvMap::for_actor(None, Game::Kotor1, false);
    head.name = "N_TraskH".into();
    let id = |ir: &ModelIr| actor.spire_portrait(ir, &ir.meshes[0]);
    head.meshes[0].texture = Some("n_traskh".into());
    assert_eq!(id(&head), u32::from(on));
    for (game, hologram) in [(Game::Kotor2, false), (Game::JediAcademy, false), (Game::Kotor1, true)] {
        assert_eq!(WornEnvMap::for_actor(None, game, hologram).spire_portrait(&head, &head.meshes[0]), 0);
    }
    for name in ["Hair03", "eyela", "f_rlweye_g", "teeth", "visor", "unidentified"] {
        head.nodes[4].name = name.into();
        assert_eq!(id(&head), 0);
    }
    head.nodes[4].name = "face".into();
    head.meshes[0].texture = Some("repaint".into());
    assert_eq!(id(&head), 0);
    for (model, texture) in [("N_RepSold", "N_REPSOLD01"), ("n_repsold_f", "N_RepSold_F01")] {
        body.name = model.into();
        body.meshes[0].texture = Some(texture.into());
        assert_eq!(id(&body), 2 * u32::from(on));
        body.name = "other".into();
        assert_eq!(id(&body), 0);
    }
    body.name = "N_RepSold".into();
    assert_eq!(id(&body), 0);
    body.meshes[0].texture = Some("n_repsold01".into());
    body.meshes[0].alpha = 0.6;
    assert_eq!(id(&body), 0);
    body.meshes[0].alpha = 1.0;
    body.meshes[0].self_illum = [0.1; 3];
    assert_eq!(id(&body), 0);
}
"""
    with tempfile.TemporaryDirectory(prefix="spire-portraits-") as work:
        project = Path(work)
        manifest = '''[workspace]
[package]
name = "portrait_check"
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
        for value in (None, "ON", "on"):
            env.pop("KJK_SPIRE_PORTRAITS", None)
            if value:
                env["KJK_SPIRE_PORTRAITS"] = value
            subprocess.run(["cargo", "run", "--offline", "--quiet", "--manifest-path",
                            str(project / "Cargo.toml"), "--", value or "off"],
                           cwd=root, env=env, check=True)
    print("Rust selector OK")


def shader(root):
    from wgpu.utils.compute import compute_with_buffers

    source = (root / "crates/game_render/src/odyssey_material_maps.wesl").read_text(encoding="utf-8")
    code = source[source.index("struct PbrProps"):source.index("fn derive_pbr(")] + """
@group(0) @binding(0) var<storage, read> input_tags: array<f32>;
@group(0) @binding(1) var<storage, read_write> output: array<vec4<f32>>;
@compute @workgroup_size(1)
fn main(@builtin(global_invocation_id) id: vec3<u32>) {
    let tag = input_tags[id.x];
    let input = PbrProps(0.47, 0.63, vec3<f32>(0.12, 0.23, 0.34), 0.41, 0.82);
    let p = spire_portrait(input, abs(tag), tag < 0.0);
    output[id.x * 2u] = vec4<f32>(p.roughness, p.metalness, p.cavity, p.shiny);
    output[id.x * 2u + 1u] = vec4<f32>(p.f0, 0.0);
}
"""
    tags = array("f", [1, 2, 3, 4, -2, -3])
    output = compute_with_buffers({0: tags}, {1: (len(tags)*8, "f")}, code, n=len(tags))[1]
    for i, tag in enumerate(tags):
        rough, metal, f0 = {2: (.60, 0, [.028]*3), 3: (.89, 0, [.035]*3)}.get(
            tag, (.47, .63, [.12, .23, .34]))
        expected = [rough, metal, .41, .82, *f0, 0]
        if not all(math.isclose(output[i*8+j], x, abs_tol=1e-6) for j, x in enumerate(expected)):
            raise ValueError(f"GPU result for tag {tag} differs from {expected}")
    print("WGSL material profiles OK")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("patched_kjk", type=Path)
    root = parser.parse_args().patched_kjk.resolve()
    subprocess.run(["git", "apply", "--reverse", "--check", str(HERE / "Spire-Light-Portraits-K1.patch")],
                   cwd=root, check=True)
    rust(root)
    shader(root)
