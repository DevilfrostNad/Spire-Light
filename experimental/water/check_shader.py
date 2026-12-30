"""Test the patched WGSL normal helpers with arithmetic and a real RG16Float render target.

Requires the patched KJK sources, wgpu-py and a compute-capable backend.
No engine resources, device-specific timings or game data are used.
"""
import argparse
from array import array
import math
from pathlib import Path
import random

import wgpu
from wgpu.utils.compute import compute_with_buffers


def function(source, name):
    start = source.index(f"fn {name}(")
    level = 0
    for end in range(source.index("{", start), len(source)):
        if source[end] == "{":
            level += 1
        elif source[end] == "}":
            level -= 1
            if not level:
                return source[start:end+1]
    raise ValueError(f"Unclosed function {name}")


def normal_functions(root):
    folder = root / "crates/game_render/src"
    read = lambda name: (folder / (name + ".wesl")).read_text(encoding="utf-8")
    main, ocean, ssr = read("odyssey"), read("odyssey_water"), read("ssr")
    return "\n".join((
        "var<private> detail_normal: vec3<f32>;",
        "var<private> spire_ocean: bool;",
        function(read("odyssey_helpers"), "safe_normalize"),
        function(ocean, "spire_filtered_normal"),
        function(main, "encode_detail_normal"),
        function(ssr, "decode_detail_normal"),
        function(ssr, "detail_normal_written"),
        function(ssr, "spire_ocean_normal"),
    ))


def packed_pass(shader, inputs):
    code = shader + """
@group(0) @binding(0) var<storage, read> inputs: array<vec4<f32>>;
@group(0) @binding(1) var<storage, read_write> outputs: array<vec4<f32>>;

@compute @workgroup_size(64)
fn main(@builtin(global_invocation_id) id: vec3<u32>) {
    let v = inputs[id.x * 2u];
    let b = inputs[id.x * 2u + 1u];
    let up = vec3<f32>(0.0, 1.0, 0.0);
    let bump = vec3<f32>(b.x, 0.0, b.y);
    let raw_n = up - vec3<f32>(v.x + v.z, 0.0, v.y + v.w) - bump;
    detail_normal = spire_filtered_normal(up, raw_n, bump, v.zw);
    spire_ocean = true;
    let stored = unpack2x16float(pack2x16float(encode_detail_normal()));
    let result = spire_ocean_normal(stored);
    spire_ocean = false;
    let plain = spire_ocean_normal(encode_detail_normal());
    let clear = spire_ocean_normal(vec2<f32>(4.0));
    let bad = dot(plain, plain) + dot(clear, clear);
    outputs[id.x] = vec4<f32>(result, bad);
}
"""
    return compute_with_buffers({0: inputs}, {1: (4096 * 4, "f")}, code, n=64)[1]


def texture_pass(device, shader, inputs):
    # The first 64 rows cover the synthetic waves. Row 64 has ordinary
    # normals. The last row stays at the same clear value as in KJK.
    code = shader + """
@group(0) @binding(0) var<storage, read> inputs: array<vec4<f32>>;
@vertex fn vertex(@builtin(vertex_index) i: u32) -> @builtin(position) vec4<f32> {
    let xy = array<vec2<f32>, 3>(vec2<f32>(-1, -1), vec2<f32>(3, -1), vec2<f32>(-1, 3));
    return vec4<f32>(xy[i], 0, 1);
}
@fragment fn fragment(@builtin(position) screen: vec4<f32>) -> @location(0) vec2<f32> {
    let pixel = vec2<u32>(screen.xy);
    if pixel.y >= 65u { discard; }
    let i = (pixel.y % 64u) * 64u + pixel.x;
    let v = inputs[i * 2u];
    let b = inputs[i * 2u + 1u];
    let up = vec3<f32>(0.0, 1.0, 0.0);
    let bump = vec3<f32>(b.x, 0.0, b.y);
    let raw_n = up - vec3<f32>(v.x + v.z, 0.0, v.y + v.w) - bump;
    detail_normal = spire_filtered_normal(up, raw_n, bump, v.zw);
    spire_ocean = pixel.y < 64u;
    return encode_detail_normal();
}
@group(0) @binding(1) var normals: texture_2d<f32>;
@group(0) @binding(2) var<storage, read_write> outputs: array<vec4<f32>>;
@compute @workgroup_size(64)
fn readback(@builtin(global_invocation_id) id: vec3<u32>) {
    let encoded = textureLoad(normals, vec2<i32>(id.xy), 0).rg;
    let n = spire_ocean_normal(encoded);
    let ok_clear = id.y != 65u || all(encoded == vec2<f32>(4.0));
    let ok_plain = id.y != 64u || detail_normal_written(encoded);
    outputs[id.y * 64u + id.x] = vec4<f32>(n, select(1.0, 0.0, ok_clear && ok_plain));
}
"""
    module = device.create_shader_module(code=code)
    writer = device.create_render_pipeline(
        layout="auto", vertex={"module": module, "entry_point": "vertex"},
        fragment={"module": module, "entry_point": "fragment", "targets": [{"format": "rg16float"}]})
    reader = device.create_compute_pipeline(
        layout="auto", compute={"module": module, "entry_point": "readback"})
    source = device.create_buffer_with_data(data=inputs, usage=wgpu.BufferUsage.STORAGE)
    dest = device.create_buffer(size=64 * 66 * 16,
                                usage=wgpu.BufferUsage.STORAGE | wgpu.BufferUsage.COPY_SRC)
    view = device.create_texture(
        size=(64, 66, 1), format="rg16float",
        usage=wgpu.TextureUsage.RENDER_ATTACHMENT | wgpu.TextureUsage.TEXTURE_BINDING).create_view()
    write_group = device.create_bind_group(
        layout=writer.get_bind_group_layout(0),
        entries=[{"binding": 0, "resource": {"buffer": source}}])
    read_group = device.create_bind_group(
        layout=reader.get_bind_group_layout(0),
        entries=[{"binding": 1, "resource": view}, {"binding": 2, "resource": {"buffer": dest}}])
    encoder = device.create_command_encoder()
    draw = encoder.begin_render_pass(color_attachments=[
        {"view": view, "resolve_target": None, "load_op": "clear",
         "clear_value": (4, 4, 0, 0), "store_op": "store"}])
    draw.set_pipeline(writer)
    draw.set_bind_group(0, write_group)
    draw.draw(3)
    draw.end()
    read = encoder.begin_compute_pass()
    read.set_pipeline(reader)
    read.set_bind_group(0, read_group)
    read.dispatch_workgroups(1, 66, 1)
    read.end()
    device.queue.submit([encoder.finish()])
    result = device.queue.read_buffer(dest).cast("f")
    if any(result[4096 * 4:]):
        raise AssertionError("Invalid RG16Float sentinel or untagged normal")
    return result[:4096 * 4]


def unit(xyz):
    return [v / math.hypot(*xyz) for v in xyz]


def test(root):
    count = 4096
    rng = random.Random(26)
    inputs, expected = array("f"), []
    for i in range(count):
        x, y, fx, fy, bx, by = [rng.uniform(-r, r) if i else 0
                                for r in (0.65, 0.65, 0.2, 0.2, 0.09, 0.09)]
        inputs.extend((x, y, fx, fy, bx, by, 0, 0))
        nx, ny, nz = unit((-x - 0.25 * (fx + bx), 1, -y - 0.25 * (fy + by)))
        expected.append(unit((0.96 * nx, 0.96 * ny + 0.04, 0.96 * nz)))
    device = wgpu.utils.get_default_device()
    print("Adapter:", device.adapter.info["device"])
    shader = normal_functions(root)
    validate("pack2x16float", packed_pass(shader, inputs), expected)
    validate("RG16Float texture", texture_pass(device, shader, inputs), expected)
    print("PASS: filtered normal, packed half precision, render target, clear and untagged pixels")


def validate(label, data, expected):
    errors = []
    for i, normal in enumerate(expected):
        x, y, z, rejected = data[4*i:4*i+4]
        if rejected != 0 or y <= 0.25 or not math.isclose(math.hypot(x, y, z), 1, abs_tol=0.00001):
            raise AssertionError(f"Wrong normal or failed tag rejection at sample {i}")
        dot = sum(a*b for a, b in zip(unit((x, y, z)), normal))
        errors.append(math.degrees(math.acos(max(-1, min(1, dot)))))
    print(f"{label}: {len(expected)} normals, max deviation {max(errors):.5f} degrees")
    if max(errors) > 0.25:
        raise AssertionError("Excessive round-trip error")


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("kjk", type=Path, help="Patched KJK source tree")
    test(cli.parse_args().kjk)
