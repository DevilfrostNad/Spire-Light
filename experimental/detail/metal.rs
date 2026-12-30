// Analytic surfaces in metres. Only the routing keys come from the allowlist.
// The front is +Z, up is +Y. The two UV islands meet at the central cross-section.
fn metal() {
    let parts = [
        metal_part(Body, "armor", "PMBCM", 0.220, 10, 4, 0.0008),
        metal_part(Weapon, "weapons", "W_BlstrPstl_001", 0.030, 18, 8, 0.00045),
        metal_part(Droid, "droids", "C_DrdProt", 0.105, 10, 3, 0.0007),
    ];
    serde_json::to_writer(std::io::stdout(), &json!({ "parts": parts })).unwrap();
}

fn metal_part(
    kind: DetailKind,
    id: &str,
    name: &str,
    radius: f32,
    columns: u32,
    half_rows: u32,
    cap: f32,
) -> Value {
    let center = Vec3::Z
        * match kind {
            Body => -0.5 * radius * (1. + 47_f32.to_radians().cos()),
            Weapon => 0.,
            Droid => -0.5 * radius * (1. + 68_f32.to_radians().cos() * 36_f32.to_radians().cos()),
            Head => unreachable!(),
        };
    let mut m = MeshIr {
        positions: vec![],
        normals: vec![],
        indices: vec![],
        uv1: vec![],
        uv2: vec![],
        skinned: kind == Body,
        skin: None,
        ..mesh()
    };
    let stride = columns + 1;
    for island in 0..2 {
        for row in 0..=half_rows {
            let v = row as f32 / half_rows as f32;
            let t = v + (island as f32 - 1.);
            for col in 0..=columns {
                let u = col as f32 / columns as f32;
                let s = 2. * u - 1.;
                let (normal, offset) = match kind {
                    Body => {
                        // A bent sheet with a shorter span near either side.
                        let (x, z) = (47. * s).to_radians().sin_cos();
                        (
                            Vec3::new(x, 0., z),
                            Vec3::Y * (0.130 * t * (1. - 0.18 * s.powi(4))),
                        )
                    }
                    Weapon => {
                        // A hollow sleeve along X. Close the back exactly across the UV cut.
                        let a = if col == columns { -1. } else { s };
                        let (y, z) = (180. * a).to_radians().sin_cos();
                        (Vec3::new(0., -y, z), Vec3::X * (0.095 * t))
                    }
                    Droid => {
                        // A doubly curved shell cut from a sphere.
                        let (x, z) = (68. * s).to_radians().sin_cos();
                        let (y, r) = (36. * t).to_radians().sin_cos();
                        (Vec3::new(x * r, y, z * r), Vec3::ZERO)
                    }
                    Head => unreachable!(),
                };
                let i = m.positions.len() as u32;
                m.positions
                    .push((center + normal * radius + offset).to_array());
                m.normals.push(normal.to_array());
                m.uv1.push([u, 0.4 * v + 0.6 * island as f32]);
                if col < columns && row < half_rows {
                    let j = i + stride;
                    m.indices.extend([i, i + 1, j, j, i + 1, j + 1]);
                }
            }
        }
    }
    if m.skinned {
        m.skin = Some(skin(m.positions.len(), true));
    }
    let mut ir = model(name);
    ir.nodes.push(node("panel"));
    ir.meshes.push(m.clone());
    let added = trial(&mut ir, kind);
    let b = &ir.meshes[0];
    let n = m.positions.len();
    assert!(added > 0 && added <= if kind == Weapon { 768 } else { 2048 });
    assert_eq!(b.positions.len(), n + added);
    assert_eq!(b.indices.len(), m.indices.len() + 6 * added);
    assert_eq!(&b.positions[..n], m.positions);
    assert_eq!(&b.normals[..n], m.normals);
    assert_eq!(&b.uv1[..n], m.uv1);
    if let Some(a) = &m.skin {
        let s = b.skin.as_ref().unwrap();
        assert_eq!(&s.vertex_weights[..n], a.vertex_weights);
        assert_eq!(&s.vertex_joints[..n], a.vertex_joints);
    }

    // Both charts use a regular grid, so every edge midpoint has unique UVs.
    // Pair each inserted point with its source chord independently of split order.
    let edges = |mesh: &MeshIr| {
        let mut counts = std::collections::BTreeMap::new();
        for &[a, b, c] in mesh.indices.as_chunks::<3>().0 {
            for (i, j) in [(a, b), (b, c), (c, a)] {
                *counts.entry((i.min(j), i.max(j))).or_insert(0) += 1;
            }
        }
        counts
    };
    let source = edges(&m);
    let result = edges(b);
    let boundary = |edges: &std::collections::BTreeMap<_, i32>| {
        edges
            .iter()
            .filter_map(|(&edge, &count)| {
                assert!(matches!(count, 1 | 2));
                (count == 1).then_some(edge)
            })
            .collect::<Vec<_>>()
    };
    let rim = boundary(&source);
    assert_eq!(rim.len(), (4 * (columns + half_rows)) as usize);
    assert_eq!(rim, boundary(&result));
    let seam = (stride * half_rows) as usize;
    for i in seam..seam + stride as usize {
        assert_eq!(m.positions[i], m.positions[i + stride as usize]);
        assert_ne!(m.uv1[i], m.uv1[i + stride as usize]);
    }
    let error = |p: Vec3| {
        let mut radial = p - center;
        match kind {
            Body => radial.y = 0.,
            Weapon => radial.x = 0.,
            _ => {}
        }
        (radial.length() - radius).abs() * 1000.
    };
    let mut before = 0.;
    let mut after = 0.;
    let mut inserted = std::collections::BTreeMap::new();
    for k in n..n + added {
        assert!(inserted.insert(b.uv1[k].map(f32::to_bits), k).is_none());
    }
    for &(i, j) in source.keys().filter(|e| !result.contains_key(e)) {
        let (i, j) = (i as usize, j as usize);
        let uv = [0, 1].map(|d| (m.uv1[i][d] + m.uv1[j][d]) * 0.5);
        let k = inserted.remove(&uv.map(f32::to_bits)).unwrap();
        for endpoint in [i, j] {
            assert_eq!(result[&(endpoint as u32, k as u32)], 2);
        }
        let chord = (Vec3::from_array(m.positions[i]) + Vec3::from_array(m.positions[j])) * 0.5;
        let split = Vec3::from_array(b.positions[k]);
        assert!(split.distance(chord) <= cap + 1e-6);
        assert!(error(split) < error(chord));
        before += error(chord);
        after += error(split);
    }
    assert!(inserted.is_empty());
    assert!(after < before * 0.6);
    json!({
        "id": id, "positions": m.positions, "normals": m.normals, "indices": m.indices,
        "after": {"positions": b.positions, "normals": b.normals, "indices": b.indices},
        "error_before_mm": before / added as f32, "error_after_mm": after / added as f32,
    })
}
