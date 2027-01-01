    // Unmasked skin and eye presets only. An authored material, an
    // environment reflection or a static room keeps its own response.
    let eyes = params.ambient.w == 4.0;
    let portrait = (eyes || params.ambient.w == 2.0) && has_normal
        && (lights.enhanced & PBR_BIT) != 0u
        && (params.flags & (PROBED | HAS_PBR_RM | ENVMAP | UNLIT | ROOM)) == PROBED;
    if portrait {
        let backlit = 1.0 - smoothstep(0.02, 0.28, cur_luma);
        // Keep eyes readable beside the lifted skin in deep shadow.
        // The extra fill scales with backlit squared and retains AO.
        let eye_gain = 2.0 + 0.8 * backlit;
        let bounce = select(2.5, eye_gain, eyes) * min(1.0, 0.35 / lift) * backlit;
        return lin + fill * max(regular, bounce);
    }
