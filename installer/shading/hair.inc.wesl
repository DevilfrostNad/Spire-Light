    // Lift shadowed strands with the existing ambient tint and AO.
    // Favour the crown over underside surfaces. Cap at 35% as for skin.
    if params.ambient.w == 5.0 && has_normal
        && (lights.enhanced & PBR_BIT) != 0u
        && (params.flags & (PROBED | HAS_PBR_RM | ENVMAP | UNLIT | ROOM)) == PROBED {
        let crown = smoothstep(-0.45, 0.85, normal.y);
        let shade = 1.0 - smoothstep(0.02, 0.44, cur_luma);
        let strands = (2.8 + 3.2 * crown) * min(1.0, 0.35 / lift) * shade;
        return lin + fill * max(regular, strands);
    }
