// Adapted from kjk-engine/kjk 5a13aa7, crates/game_render/src/legacy_blend.wesl
// MIT License
//
// Copyright (c) 2026 the kjk contributors
//
// Permission is hereby granted, free of charge, to any person obtaining a copy
// of this software and associated documentation files (the "Software"), to deal
// in the Software without restriction, including without limitation the rights
// to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
// copies of the Software, and to permit persons to whom the Software is
// furnished to do so, subject to the following conditions:
//
// The above copyright notice and this permission notice shall be included in all
// copies or substantial portions of the Software.
//
// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
// IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
// FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
// AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
// LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
// OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
// SOFTWARE.

// Override only with KJK_SPIRE_LAYER_GUARD=on on a compatible player.
// Full clears set both alpha tags to one. The zero-alpha scissored
// clear is disabled on this path. Reject bad tags in both outputs.
// Composites gamma-encoded legacy transparents (`accum_colour`,
// `transmittance`) over the single-sample linear HDR scene (`scene`) while
// preserving linear HDR background highlights above 1.0.

import bevy_core_pipeline::fullscreen_vertex_shader::FullscreenVertexOutput;
import kjk::lighting::{legacy_over, legacy_reactivity};

@group(0) @binding(0) var scene: texture_2d<f32>;
@group(0) @binding(1) var accum_colour: texture_2d<f32>;
@group(0) @binding(2) var transmittance: texture_2d<f32>;
@group(0) @binding(3) var<uniform> bounds: vec4<u32>;

struct CompositeReactiveOut {
    @location(0) color: vec4<f32>,
    @location(1) mask: vec4<f32>,
}

struct ClearOut {
    @location(0) accum: vec4<f32>,
    @location(1) trans: vec4<f32>,
}

@fragment
fn clear_mrt(in: FullscreenVertexOutput) -> ClearOut {
    return ClearOut(vec4<f32>(0.0, 0.0, 0.0, 0.0), vec4<f32>(1.0, 1.0, 1.0, 1.0));
}

@fragment
fn copy_touched(in: FullscreenVertexOutput) -> @location(0) vec4<f32> {
    let pixel = vec2<u32>(in.position.xy);
    let accum = textureLoad(accum_colour, pixel, 0).rgb;
    if all(accum == vec3<f32>(0.0)) {
        let trans = textureLoad(transmittance, pixel, 0).rgb;
        if all(trans == vec3<f32>(1.0)) {
            discard;
        }
    }
    return textureLoad(scene, pixel, 0);
}

@fragment
fn composite_inplace(in: FullscreenVertexOutput) -> @location(0) vec4<f32> {
    let pixel = vec2<u32>(in.position.xy);
    if any(pixel < bounds.xy) || any(pixel >= bounds.zw) {
        discard;
    }
    let a = textureLoad(accum_colour, pixel, 0);
    let t = textureLoad(transmittance, pixel, 0);
    let intact = a.a == 1.0 && t.a == 1.0;
    let accum = select(vec3<f32>(0.0), a.rgb, intact);
    let trans = select(vec3<f32>(1.0), t.rgb, intact);
    if all(accum == vec3<f32>(0.0)) && all(trans == vec3<f32>(1.0)) {
        discard;
    }
    let bg = textureLoad(scene, pixel, 0);
    return vec4<f32>(legacy_over(bg.rgb, accum, trans), bg.a);
}

@fragment
fn fragment(in: FullscreenVertexOutput) -> @location(0) vec4<f32> {
    let pixel = vec2<u32>(in.position.xy);
    let bg = textureLoad(scene, pixel, 0);
    if any(pixel < bounds.xy) || any(pixel >= bounds.zw) {
        return bg;
    }
    let a = textureLoad(accum_colour, pixel, 0);
    let t = textureLoad(transmittance, pixel, 0);
    let intact = a.a == 1.0 && t.a == 1.0;
    let accum = select(vec3<f32>(0.0), a.rgb, intact);
    let trans = select(vec3<f32>(1.0), t.rgb, intact);
    if all(accum == vec3<f32>(0.0)) && all(trans == vec3<f32>(1.0)) {
        return bg;
    }
    return vec4<f32>(legacy_over(bg.rgb, accum, trans), bg.a);
}

@fragment
fn composite_inplace_reactive(in: FullscreenVertexOutput) -> CompositeReactiveOut {
    let pixel = vec2<u32>(in.position.xy);
    if any(pixel < bounds.xy) || any(pixel >= bounds.zw) {
        discard;
    }
    let a = textureLoad(accum_colour, pixel, 0);
    let t = textureLoad(transmittance, pixel, 0);
    let intact = a.a == 1.0 && t.a == 1.0;
    let accum = select(vec3<f32>(0.0), a.rgb, intact);
    let trans = select(vec3<f32>(1.0), t.rgb, intact);
    if all(accum == vec3<f32>(0.0)) && all(trans == vec3<f32>(1.0)) {
        discard;
    }
    let bg = textureLoad(scene, pixel, 0);
    let reactive = legacy_reactivity(accum, trans);
    return CompositeReactiveOut(
        vec4<f32>(legacy_over(bg.rgb, accum, trans), bg.a),
        vec4<f32>(reactive, 0.0, 0.0, 1.0),
    );
}

@fragment
fn fragment_reactive(in: FullscreenVertexOutput) -> CompositeReactiveOut {
    let pixel = vec2<u32>(in.position.xy);
    let bg = textureLoad(scene, pixel, 0);
    if any(pixel < bounds.xy) || any(pixel >= bounds.zw) {
        return CompositeReactiveOut(bg, vec4<f32>(0.0, 0.0, 0.0, 1.0));
    }
    let a = textureLoad(accum_colour, pixel, 0);
    let t = textureLoad(transmittance, pixel, 0);
    let intact = a.a == 1.0 && t.a == 1.0;
    let accum = select(vec3<f32>(0.0), a.rgb, intact);
    let trans = select(vec3<f32>(1.0), t.rgb, intact);
    if all(accum == vec3<f32>(0.0)) && all(trans == vec3<f32>(1.0)) {
        return CompositeReactiveOut(bg, vec4<f32>(0.0, 0.0, 0.0, 1.0));
    }
    let reactive = legacy_reactivity(accum, trans);
    return CompositeReactiveOut(
        vec4<f32>(legacy_over(bg.rgb, accum, trans), bg.a),
        vec4<f32>(reactive, 0.0, 0.0, 1.0),
    );
}
