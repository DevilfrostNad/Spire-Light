@if(ENHANCED_LIGHTING && HAS_LIGHTMAP_TEX && !TRANSPARENT_SURFACE && !HAS_EMISSIVE_MAP) {
    // KJK marks lightmapped rooms UNLIT to skip dynamic actor lighting.
    // The caller already excludes water and overlays. Skip cutouts, lamps,
    // animated materials and surfaces with their own reflections or glow.
    let solid_room = ROOM | HAS_LIGHTMAP | OPAQUE_SURFACE;
    let other_surface = PROBED | ENVMAP | LAMP_TEXELS | PUNCH_THROUGH;
    if (params.flags & (solid_room | other_surface)) == solid_room
        && params.slot == 0u && all(params.self_illum.rgb == vec3<f32>(0.0)) {
        // When fill dominates, let part of it follow the local lightmap
        // colour and intensity. Both inputs already include occlusion.
        // The original light and the deep-shadow guard stay intact.
        let added_luma = target_luma * regular;
        let share = added_luma / max(cur_luma + added_luma, 1e-5);
        let response = 0.40 * smoothstep(0.25, 0.75, share);
        return lin + mix(fill * regular, lin * share, response);
    }
}
