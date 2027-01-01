    // A K1 head mask carries explicit skin, cornea and hair weights.
    // Leave genuine roughness maps and the unpainted fraction alone.
    if params.ambient.w == 6.0 && has_normal
        && (lights.enhanced & PBR_BIT) != 0u
        && (params.flags & (PROBED | HAS_PBR_RM | ENVMAP | UNLIT | ROOM)) == (PROBED | HAS_PBR_RM) {
        let crown = smoothstep(-0.45, 0.85, normal.y);
        let backlight = 1.0 - smoothstep(0.02, 0.28, cur_luma);
        let shade = 1.0 - smoothstep(0.02, 0.44, cur_luma);
        let scale = min(1.0, 0.35 / lift);
        let strands = (4.0 + 5.0 * crown) * shade;
        let weights = spire_weights.xyz;
        let gain = vec3<f32>(2.5 * backlight, (2.0 + 0.8 * backlight) * backlight, strands);
        return lin + fill * (regular + dot(weights, max(vec3<f32>(0.0), gain * scale - vec3<f32>(regular))));
    }
