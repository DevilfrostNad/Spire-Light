// Spire Light: soften only bright additive light in the legacy blend.
// The original pass still handles mixed transparency and invalid samples.
fn spire_soft_flash(light: vec3<f32>, trans: vec3<f32>) -> vec3<f32> {
    if any(trans != vec3<f32>(1.0)) || !all(light >= vec3<f32>(0.0)) || !all(light <= vec3<f32>(65504.0)) {
        return light;
    }
    let peak = max(light.r, max(light.g, light.b));
    if peak <= 0.45 {
        return light;
    }
    // Unit slope at the join, approaching 1.00. Scale RGB together.
    let excess = peak - 0.45;
    let limited = 0.45 + 0.55 * excess / (0.55 + excess);
    return light * (limited / peak);
}
