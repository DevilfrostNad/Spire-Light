    // Unmasked skin and eye presets only. An authored material, an
    // environment reflection or a static room keeps its own response.
    let eyes = params.ambient.w == 4.0;
    let portrait = (eyes || params.ambient.w == 2.0) && has_normal
        && (lights.enhanced & PBR_BIT) != 0u
        && (params.flags & (PROBED | HAS_PBR_RM | ENVMAP | UNLIT | ROOM)) == PROBED;
    if portrait {
        let backlit = 1.0 - smoothstep(0.02, 0.28, cur_luma);
        let bounce = select(2.5, 2.0, eyes) * min(1.0, 0.35 / lift) * backlit;
        return lin + fill * max(regular, bounce);
    }
