// Feed the same synthetic bust as the 0.7 lab through both independent paths.
// The old and new passes start with separate copies of the input.
fn sample() {
    regression();
    let mut scene: Value = serde_json::from_reader(std::io::stdin()).unwrap();
    let mut head = model("bust");
    let mut body = model("pfbbm");
    let mut links = vec![];
    let parts = scene["parts"].as_array_mut().unwrap();
    for (i, p) in parts.iter().enumerate() {
        let role = p["role"].as_str().unwrap();
        if role == "fixed" {
            continue;
        }
        let cloth = role == "cloth";
        let target = if cloth { &mut body } else { &mut head };
        let positions: Vec<[f32; 3]> = serde_json::from_value(p["positions"].clone()).unwrap();
        let mut bind = skin(positions.len(), cloth);
        if role == "face" {
            for (p, w) in positions.iter().zip(&mut bind.vertex_weights) {
                if p[1] < 0.058 && p[2] > 0.035 {
                    *w = [0., 1., 0., 0.];
                }
            }
        }
        let skinned = role != "hair";
        links.push((i, cloth, target.meshes.len()));
        target.meshes.push(MeshIr {
            node: target.nodes.len(),
            positions,
            normals: serde_json::from_value(p["normals"].clone()).unwrap(),
            uv1: serde_json::from_value(p["uv"].clone()).unwrap(),
            uv2: vec![],
            indices: serde_json::from_value(p["indices"].clone()).unwrap(),
            skinned,
            skin: skinned.then_some(bind),
            ..mesh()
        });
        target.nodes.push(node(role));
    }
    let old = (body.clone(), head.clone());
    let base = run(&mut body.clone(), &mut head.clone())
        .into_iter()
        .sum::<usize>();
    let added = trial(&mut head, Head) + trial(&mut body, Body);
    assert_eq!(base, 4292);
    assert!(added > base);
    let mut reversed = old.1.clone();
    reversed.meshes.reverse();
    trial(&mut reversed, Head);
    for after in [&head, &reversed] {
        for role in ["face", "hair"] {
            let count = |ir: &ModelIr| {
                ir.meshes
                    .iter()
                    .filter(|m| ir.nodes[m.node].name == role)
                    .map(|m| m.positions.len())
                    .sum::<usize>()
            };
            assert!(count(after) > count(&old.1), "starved group {role}");
        }
    }
    poses(&old.1, &head, 0.0025 * 1.25);
    poses(&old.0, &body, 0.0025 * 1.25);
    eprintln!(
        "41 poses passed KJK mesh_bounds. Basic added {base} vertices, detail added {added}."
    );
    for (i, cloth, idx) in links {
        let (a, b) = if cloth {
            (&old.0.meshes[idx], &body.meshes[idx])
        } else {
            (&old.1.meshes[idx], &head.meshes[idx])
        };
        let n = a.positions.len();
        if n == b.positions.len() {
            assert_eq!(a, b);
            continue;
        }
        assert_eq!(&b.positions[..n], a.positions);
        assert_eq!(&b.normals[..n], a.normals);
        assert_eq!(&b.uv1[..n], a.uv1);
        assert_eq!(
            b.indices.len(),
            a.indices.len() + (b.positions.len() - n) * 6
        );
        if let Some(s) = &b.skin {
            let prev = a.skin.as_ref().unwrap();
            assert_eq!(&s.vertex_weights[..n], prev.vertex_weights);
            assert_eq!(&s.vertex_joints[..n], prev.vertex_joints);
        }
        parts[i]["after"] =
            json!({"positions":b.positions,"normals":b.normals,"indices":b.indices});
    }
    serde_json::to_writer(std::io::stdout(), &scene).unwrap();
}
