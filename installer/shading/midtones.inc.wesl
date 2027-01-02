@if(ENHANCED_LIGHTING && HAS_LIGHTMAP_TEX && !TRANSPARENT_SURFACE && !HAS_EMISSIVE_MAP) {
    // KJK marks lightmapped rooms UNLIT to skip dynamic actor lighting.
    // The caller already excludes water and overlays. Skip cutouts, lamps,
    // animated materials and surfaces with their own reflections or glow.
    let solid_room = ROOM | HAS_LIGHTMAP | OPAQUE_SURFACE;
    let other_surface = PROBED | ENVMAP | LAMP_TEXELS | PUNCH_THROUGH;
    if (params.flags & (solid_room | other_surface)) == solid_room
        && params.slot == 0u && all(params.self_illum.rgb == vec3<f32>(0.0)) {
        // Add diffuse bounce proportional to the room's authored light.
        // Leave zero radiance and the midtones above the knee untouched.
        let toe = 1.0 - sqrt(clamp(cur_luma / 0.075, 0.0, 1.0));
        let bounce = min(lift * 10.0, 3.5) * toe * toe;
        let added_luma = target_luma * regular;
        let share = added_luma / max(cur_luma + added_luma, 1e-5);
        let response = 0.40 * smoothstep(0.25, 0.75, share);
        return lin + mix(fill * regular, lin * share, response) + lin * bounce;
    }
}
