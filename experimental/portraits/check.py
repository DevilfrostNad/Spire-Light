"""Run the actual patched material selector and shader arithmetic on synthetic data."""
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
    viewer = (root / "crates/game/src/viewer.rs").read_text(encoding="utf-8")
    gate = viewer[viewer.index("pub struct WornEnvMap"):viewer.index("impl Placed {")]
    program = fixture[:fixture.index("fn run(")] + gate + (HERE / "selectorchecks.rs").read_text(encoding="utf-8")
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
    """Run the actual profile, diffuse, GGX and hair functions on synthetic samples."""
    from array import array
    import math
    import re
    from wgpu.utils.compute import compute_with_buffers

    src = root / "crates/game_render/src"
    read = lambda name: (src / name).read_text(encoding="utf-8")
    maps, brdf = read("odyssey_material_maps.wesl"), read("odyssey_brdf.wesl")
    tone = read("../../game/src/tone.wesl")
    # Use the no-coat variant for compute. Real bindings are replaced with
    # per-invocation values, no texture or game installation is required.
    ggx = brdf[brdf.index("struct GgxSurface"):brdf.rindex("@if(HAS_PAINT_COAT")]
    ggx = re.sub(r"@if\(HAS_PAINT_COAT \|\| WET_SURFACE\) \{.*?^\}", "", ggx,
                 flags=re.MULTILINE | re.DOTALL)
    bindings = read("odyssey_bindings.wesl")
    code = "\n".join([
        *re.findall(r"^const (?:ENVMAP|HAS_PBR_RM|PI|PBR_SPEC_CAP):.*?;", bindings, re.MULTILINE),
        "struct Params { flags: u32, ambient: vec4<f32> }",
        "var<private> params: Params;",
        tone[tone.index("fn decode_22("):tone.index("fn encode_22(")],
        maps[maps.index("struct PbrProps"):maps.index("fn compute_shading_normal(")],
        brdf[brdf.index("var<private> spire_weights"):brdf.index("fn pbr_specular_scale(")],
        ggx,
    ])
    program = code + """
@group(0) @binding(0) var<storage, read> samples: array<vec4<f32>>;
@group(0) @binding(1) var<storage, read_write> outp: array<vec4<f32>>;
@compute @workgroup_size(1)
fn main(@builtin(global_invocation_id) id: vec3<u32>) {
    let v = samples[id.x];
    let bound = v.x < 0.0;
    let tag = abs(v.x);
    params.ambient.w = tag;
    params.flags = select(0u, HAS_PBR_RM, bound);
    spire_weights = spire_profile(tag, bound, v.yzw);
    let p = spire_portrait(derive_pbr(vec3<f32>(0.6), 1.0, vec4<f32>(v.yzw, 0.0)), spire_weights);
    let n = vec3<f32>(0.0, 0.0, 1.0);
    let dx = vec3<f32>(1.0, 0.0, 0.0);
    let dy = vec3<f32>(0.0, 1.0, 0.0);
    spire_strand = spire_hair_axis(n, dx, dy, dx.xy, dy.xy);
    let x = vec3<f32>(0.6, 0.0, 0.8);
    let y = vec3<f32>(0.0, 0.6, 0.8);
    let frame = ggx_surface_prep(n, n, p.roughness, p.f0);
    let i = id.x * 6u;
    outp[i] = vec4<f32>(p.roughness, p.metalness, p.cavity, p.shiny);
    outp[i+1u] = vec4<f32>(p.f0, spire_diffuse(0.0));
    outp[i+2u] = vec4<f32>(spire_diffuse(-0.2), spire_diffuse(-0.1), spire_diffuse(0.2), spire_diffuse(1.0));
    outp[i+3u] = vec4<f32>(ggx_spec(n,n,n,p.roughness,p.f0).x, ggx_spec(n,n,-n,p.roughness,p.f0).x,
        ggx_spec(n,n,x,p.roughness,p.f0).x, ggx_spec(n,n,y,p.roughness,p.f0).x);
    outp[i+4u] = vec4<f32>(ggx_spec_fast(frame,n,n,n).x, ggx_spec_fast(frame,n,n,-n).x,
        ggx_spec_fast(frame,n,n,x).x, ggx_spec_fast(frame,n,n,y).x);
    spire_strand = spire_hair_axis(n, dx, dy, dx.xy, dx.xy);
    outp[i+5u] = vec4<f32>(ggx_spec(n,n,x,p.roughness,p.f0).x, ggx_spec(n,n,y,p.roughness,p.f0).x,
        length(spire_strand), spire_highlight(vec3<f32>(2.0)).x);
}
"""
    # Negative tags mean a bound map. Tag 6 without a map must be inert.
    rows = [(i, 0, 0, 0) for i in range(1, 7)]
    rows += [(-6, 0, 0, 0), (-6, 1, 0, 0), (-6, 0, 1, 0), (-6, 0, 0, 1),
             (-6, .5, 0, 0), (-6, 1, 1, 0)]
    rows += [(-i, .41, .62, .83) for i in range(1, 6)]
    data = array("f", (v for sample in rows for v in sample))
    raw = compute_with_buffers({0: data}, {1: (24 * len(rows), "f")}, program, n=len(rows))[1]
    result = [list(raw[24*i:24*i+24]) for i in range(len(rows))]

    def equal(got, expected):
        for x, y in zip(got, expected, strict=True):
            if not math.isclose(x, y, abs_tol=2e-6, rel_tol=2e-5):
                raise ValueError(f"GPU result {got} differs from {expected}")

    for sample, row in zip(rows, result, strict=True):
        if not all(map(math.isfinite, row)):
            raise ValueError(f"Nonfinite result for {sample}")
        equal(row[12:16], row[16:20])  # regular and fast GGX
        equal([row[13], row[20], row[22]], [0, row[21], 0])  # back light and degenerate UVs
    for i, rough, f0 in [(0, .82, .04), (1, .60, .028), (2, .89, .035),
                         (3, .27, .024), (4, .48, .04), (10, .71, .034), (11, .435, .026)]:
        equal(result[i][:7], [rough, 0, 1, 0, f0, f0, f0])
    equal(result[1][7:12], [.05, 0, .0125, .2, 1])
    equal(result[0][7:12], [0, 0, 0, .2, 1])
    equal([result[10][7], result[11][7]], [.025, .025])
    for mask, direct in [(5, 0), (6, 0), (7, 1), (8, 3), (9, 4)]:
        equal(result[mask], result[direct])
    equal(result[12][:4], [.41, .62, .83, 0])
    for row in result[13:]:
        equal(row, result[12])
    equal([result[3][23], result[4][23]], [.30, 2.0])
    if not (result[3][14] < result[3][12] <= .30001 and result[4][14] < result[4][20] < result[4][15]):
        raise ValueError("Unexpected corneal or directional hair highlight")
    print(f"WGSL profiles, masks and GGX OK ({len(rows)} samples)")

    # Rotate the key light from behind the cheek to straight on, then
    # repeat for multiple camera angles and mirrored / rotated UV islands.
    sweep = code + """
@group(0) @binding(0) var<storage, read> rays: array<vec4<f32>>;
@group(0) @binding(1) var<storage, read_write> radiance: array<vec4<f32>>;
@compute @workgroup_size(1)
fn main(@builtin(global_invocation_id) id: vec3<u32>) {
    let v = rays[id.x];
    let n = vec3<f32>(0.0, 0.0, 1.0);
    let dx = vec3<f32>(1.0, 0.0, 0.0);
    let dy = vec3<f32>(0.0, 1.0, 0.0);
    let eye = vec3<f32>(v.y, 0.0, sqrt(max(0.0, 1.0-v.y*v.y)));
    let light = vec3<f32>(sqrt(max(0.0, 1.0-v.z*v.z)), 0.0, v.z);
    let u = select(dx.xy, dy.xy, v.w > 1.5);
    let t = select(dy.xy, dx.xy, v.w > 1.5);
    spire_strand = spire_hair_axis(n, dx, dy, u * sign(v.w), t);
    spire_weights = spire_profile(v.x, false, vec3<f32>(0.0));
    let p = spire_portrait(derive_pbr(vec3<f32>(0.6), 1.0, vec4<f32>(0.0)), spire_weights);
    let frame = ggx_surface_prep(n, eye, p.roughness, p.f0);
    radiance[id.x] = vec4<f32>(ggx_spec(n,eye,light,p.roughness,p.f0).x,
        ggx_spec_fast(frame,n,eye,light).x, spire_diffuse(v.z), p.roughness);
}
"""
    rays = [(tag, camera, step/100, uv) for tag in (2, 4, 5)
            for camera in (-1, -.95, -.5, 0, .5, .95, 1)
            for step in range(-100, 101) for uv in (1, -1, 2)]
    buf = array("f", (v for ray in rays for v in ray))
    out = compute_with_buffers({0: buf}, {1: (4 * len(rays), "f")}, sweep, n=len(rays))[1]
    for i, (tag, camera, light, uv) in enumerate(rays):
        spec, fast, diffuse, _ = out[4*i:4*i+4]
        expected = max(0, light)
        if tag == 2 and abs(light) < .20:
            expected = (light + .20)**2 / .80
        equal([fast, diffuse], [spec, expected])
        if not math.isfinite(spec) or spec < 0 or (tag == 4 and spec > .30001):
            raise ValueError(f"Bad specular response at {rays[i]}")
        if light <= 0:
            equal([spec], [0])
        if uv == -1 or (uv == 2 and tag != 5):
            equal([spec], [out[4*(i - i%3)]])
        elif tag == 5 and uv == 2 and camera == 0 and .2 < light < .97:
            if spec <= out[4*(i-2)]:
                raise ValueError(f"Hair highlight did not rotate at {rays[i]}")
    print(f"WGSL lighting sweep OK ({len(rays)} rays)")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("patched_kjk", type=Path)
    root = parser.parse_args().patched_kjk.resolve()
    subprocess.run(["git", "apply", "--reverse", "--check", str(HERE / "Spire-Light-Portraits-K1.patch")],
                   cwd=root, check=True)
    rust(root)
    shader(root)
