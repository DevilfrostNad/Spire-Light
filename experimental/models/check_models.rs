//! Exercise the actual patched code with KJK's own mesh, skin and node types.
use asset_odyssey::model::{DanglyIr, IDENTITY, MeshIr, ModelIr, NodeIr, SkinIr};
use glam::Vec3;
use serde_json::{Value, json};
use spire_models::{Mode, apply};

mod spire_models;

fn node(name: &str) -> NodeIr {
    NodeIr {
        name: name.into(),
        parent: None,
        translation: [0.; 3],
        rotation: [0., 0., 0., 1.],
        world: IDENTITY,
        animated: true,
    }
}

fn model(name: &str) -> ModelIr {
    ModelIr {
        id: 0,
        name: name.into(),
        supermodel: None,
        nodes: vec![
            node("head_g"),
            node("f_jaw_g"),
            node("torso_g"),
            node("pelvis_g"),
        ],
        meshes: vec![],
        lights: vec![],
        emitters: vec![],
        animations: vec![],
        animation_scale: 1.,
        affected_by_fog: true,
        refusals: vec![],
        folded: vec![],
    }
}

fn skin(n: usize, cloth: bool) -> SkinIr {
    SkinIr {
        joints: if cloth { vec![2, 3] } else { vec![0, 1] },
        inverse_binds: vec![IDENTITY; 2],
        rest_inverse_binds: vec![IDENTITY; 2],
        vertex_joints: vec![[0, 1, 0, 0]; n],
        vertex_weights: vec![[1., 0., 0., 0.]; n],
    }
}

fn mesh() -> MeshIr {
    MeshIr {
        node: 4,
        positions: vec![
            [-0.02, 0., 0.],
            [0.02, 0., 0.],
            [0., 0.02, 0.],
            [0., -0.02, 0.],
        ],
        normals: vec![
            [-0.3, 0., 0.9539392],
            [0.3, 0., 0.9539392],
            [0., 0., 1.],
            [0., 0., 1.],
        ],
        uv1: vec![[0., 0.5], [1., 0.5], [0.5, 1.], [0.5, 0.]],
        uv2: vec![[1., 1.], [0., 1.], [0.5, 0.], [0.5, 0.]],
        indices: vec![0, 1, 2, 1, 0, 3],
        texture: Some("lab".into()),
        lightmap: None,
        transparency_hint: 0,
        skinned: true,
        shadow: true,
        self_illum: [0.; 3],
        alpha: 1.,
        ambient: [1.; 3],
        diffuse: [1.; 3],
        uv_scroll: None,
        skin: Some(skin(4, false)),
        dangly: None,
        referenced: false,
    }
}

fn pair() -> (ModelIr, ModelIr) {
    let mut body = model("PMBBM");
    let mut head = model("portrait");
    body.nodes.push(node("torso"));
    body.meshes.push(MeshIr {
        skin: Some(skin(4, true)),
        ..mesh()
    });
    head.nodes.extend([node("face"), node("Hair03")]);
    head.meshes.extend([
        mesh(),
        MeshIr {
            node: 5,
            skin: None,
            skinned: false,
            ..mesh()
        },
    ]);
    (body, head)
}

fn run(body: &mut ModelIr, head: &mut ModelIr) -> [usize; 3] {
    apply(Mode::On, body, head, |_, _, _| false)
}

fn regression() {
    // loose_wear reserves the head root at body.nodes.len().
    let (mut b, mut h) = pair();
    let hair = b.nodes.len() + 1 + h.meshes[1].node;
    assert_eq!(
        apply(Mode::On, &mut b, &mut h, |head, _, node| head
            && node == hair),
        [1, 0, 1]
    );
    // Cross-section of a cylinder of radius 50 mm. The ideal point at
    // the centre of the 20 mm chord is known independently of the patch.
    let (mut b, mut h) = pair();
    let m = &mut h.meshes[0];
    m.positions[0][0] = -0.010;
    m.positions[1][0] = 0.010;
    let nz = 0.96_f32.sqrt();
    m.normals[0] = [-0.2, 0., nz];
    m.normals[1] = [0.2, 0., nz];
    let ideal = 0.05 * (1. - nz);
    assert_eq!(run(&mut b, &mut h)[0], 1);
    let error = (h.meshes[0].positions[4][2] - ideal).abs();
    assert!(error < ideal * 0.04);
    eprintln!(
        "50 mm radius, 20 mm chord. Midpoint error {:.4} -> {:.4} mm",
        ideal * 1000.,
        error * 1000.
    );

    for (mode, expected) in [
        ("", [0, 0, 0]),
        ("off", [0, 0, 0]),
        ("yes", [0, 0, 0]),
        ("on", [1, 1, 1]),
        ("face", [1, 0, 0]),
        ("hair", [0, 1, 0]),
        ("cloth", [0, 0, 1]),
    ] {
        let (mut b, mut h) = pair();
        assert_eq!(
            apply(Mode::parse(mode), &mut b, &mut h, |_, _, _| false),
            expected
        );
    }
    let (mut b, mut h) = pair();
    let original = h.meshes.clone();
    assert_eq!(apply(Mode::On, &mut b, &mut h, |_, _, _| true), [0, 0, 0]);
    assert_eq!(h.meshes, original);
    assert_eq!(run(&mut b, &mut h), [1, 1, 1]);
    let face = &h.meshes[0];
    assert_eq!(face.positions.len(), 5);
    assert_eq!(face.indices.len(), 12);
    assert_eq!(face.uv1[4], [0.5, 0.5]);
    assert_eq!(face.uv2[4], [0.5, 1.]);
    assert_eq!(face.normals[4], [0., 0., 1.]);
    assert!((face.positions[4][2] - 0.0015).abs() < 1e-7);
    assert_eq!(face.indices.iter().filter(|&&v| v == 4).count(), 4);
    let binding = face.skin.as_ref().unwrap();
    assert_eq!(binding.vertex_joints[4], binding.vertex_joints[0]);
    assert_eq!(binding.vertex_weights[4], binding.vertex_weights[0]);
    for name in ["pmbam", "pmbim", "droid", "cloth", "pfbcl"] {
        let (mut b, mut h) = pair();
        b.name = name.into();
        assert_eq!(run(&mut b, &mut h)[2], 0);
    }
    for name in [
        "eyelid",
        "teethUa",
        "tongue",
        "eyelash",
        "Hair_lEkku",
        "hair_brow",
        "mask",
        "unknown",
    ] {
        let (mut b, mut h) = pair();
        h.nodes[4] = node(name);
        assert_eq!(run(&mut b, &mut h)[0], 0);
    }
    let (mut b, mut h) = pair();
    h.nodes[4] = node("skin01");
    h.meshes[0].skin.as_mut().unwrap().vertex_weights[2] = [0., 1., 0., 0.];
    assert_eq!(run(&mut b, &mut h)[0], 1);
    for case in 0..21 {
        let (mut b, mut h) = pair();
        let m = &mut h.meshes[0];
        match case {
            0 => m.indices.truncate(3),
            1 => m.indices.extend([0, 1, 3]),
            2 => m.indices[3..].copy_from_slice(&[0, 1, 3]),
            3 => m.indices[2] = u32::MAX,
            4 => m.normals.fill([0., 0., 1.]),
            5 => m.normals[0] = [0., 0., -1.],
            6 => m.positions[2] = m.positions[0],
            7 => m.uv1.pop().map(|_| ()).unwrap(),
            8 => m.skin.as_mut().unwrap().vertex_weights[0] = [0.5, 0.5, 0., 0.],
            9 => m.skin.as_mut().unwrap().vertex_joints[0][0] = 42,
            10 => {
                m.dangly = Some(DanglyIr {
                    displacement: 1.,
                    tightness: 1.,
                    period: 1.,
                    constraints: vec![1.; 4],
                    rest: m.positions.clone(),
                })
            }
            11 => m.alpha = 0.9,
            12 => m.transparency_hint = 1,
            13 => m.skin = None,
            14 => m.self_illum = [1.; 3],
            15 => m.uv_scroll = Some([0., 1.]),
            16 => m.positions[0][0] = f32::INFINITY,
            17 => m.uv2.clear(), // separate UV seam, coincident but not shared
            18 => m.normals[1] = [0.; 3],
            19 => m.indices.push(1),
            _ => m.referenced = true,
        }
        if case == 17 {
            m.positions.extend_from_within(..2);
            m.normals.extend_from_within(..2);
            m.uv1.extend([[0., 0.], [1., 0.]]);
            m.skin = Some(skin(6, false));
            m.indices[3..].copy_from_slice(&[5, 4, 3]);
        }
        let untouched = m.clone();
        assert_eq!(run(&mut b, &mut h)[0], 0, "case {case}");
        assert_eq!(h.meshes[0], untouched);
    }
    // Both endpoints are garment bones but their linear blends differ.
    let (mut b, mut h) = pair();
    b.meshes[0].skin.as_mut().unwrap().vertex_weights[0] = [0.7, 0.3, 0., 0.];
    assert_eq!(run(&mut b, &mut h)[2], 0);
    eprintln!("Modes, filters, two UV channels, skinning, solver masks and edge rejection passed.");
}

// Exercise KJK's actual weighted transforms with a moving head and jaw.
// The garment twists in the other direction. The old surface is a subset
// of the new vertices, and an added point stays within its rest-pose cap
// of the transformed edge because its endpoints share the same skinning.
fn poses(old: &ModelIr, new: &ModelIr, cap: f32) {
    use asset_odyssey::model::matrix;
    for step in -20..=20 {
        let t = step as f32 / 20.;
        let mut worlds = vec![IDENTITY; old.nodes.len()];
        worlds.fill(matrix(
            [0., 0., 0.],
            glam::Quat::from_rotation_y(t).to_array(),
        ));
        worlds[1] = matrix(
            [0., -0.01 * t.abs(), 0.],
            (glam::Quat::from_rotation_y(t) * glam::Quat::from_rotation_x(0.35 * t.abs()))
                .to_array(),
        );
        worlds[2] = matrix([0.; 3], glam::Quat::from_rotation_z(-0.4 * t).to_array());
        let before = old.mesh_bounds(&worlds);
        let after = new.mesh_bounds(&worlds);
        assert_eq!(before.len(), after.len());
        for (a, b) in before.iter().zip(after) {
            for k in 0..6 {
                assert!((a[k] - b[k]).abs() < cap + 1e-6);
                if k < 3 {
                    assert!(b[k] <= a[k]);
                } else {
                    assert!(b[k] >= a[k]);
                }
            }
        }
    }
}

fn main() {
    regression();
    let mut demo: Value = serde_json::from_reader(std::io::stdin()).unwrap();
    let mut head = model("bust");
    let mut body = model("pfbbm");
    let parts = demo["parts"].as_array_mut().unwrap();
    let mut links = vec![];
    for (i, p) in parts.iter().enumerate() {
        let role = p["role"].as_str().unwrap();
        if role == "fixed" {
            continue;
        }
        let cloth = role == "cloth";
        let target = if cloth { &mut body } else { &mut head };
        let vertex: Vec<[f32; 3]> = serde_json::from_value(p["positions"].clone()).unwrap();
        let skinned = role != "hair";
        let mut bind = skin(vertex.len(), cloth);
        if role == "face" {
            // Reserve a moving jaw zone on the synthetic model.
            for (p, w) in vertex.iter().zip(&mut bind.vertex_weights) {
                if p[1] < 0.058 && p[2] > 0.035 {
                    *w = [0., 1., 0., 0.];
                }
            }
        }
        let m = MeshIr {
            node: target.nodes.len(),
            positions: vertex,
            normals: serde_json::from_value(p["normals"].clone()).unwrap(),
            uv1: serde_json::from_value(p["uv"].clone()).unwrap(),
            uv2: vec![],
            indices: serde_json::from_value(p["indices"].clone()).unwrap(),
            skinned,
            skin: skinned.then_some(bind),
            ..mesh()
        };
        target.nodes.push(node(role));
        links.push((i, cloth, target.meshes.len()));
        target.meshes.push(m);
    }
    let old = (body.clone(), head.clone());
    let counts = run(&mut body, &mut head);
    poses(&old.1, &head, 0.0025);
    poses(&old.0, &body, 0.003);
    eprintln!("41 poses passed KJK mesh_bounds for the test head and jacket.");
    assert!(counts.into_iter().all(|n| n > 0 && n <= 2048));
    let mut max = [0.0f32; 3];
    for (i, cloth, idx) in links {
        let (a, b) = if cloth {
            (&old.0.meshes[idx], &body.meshes[idx])
        } else {
            (&old.1.meshes[idx], &head.meshes[idx])
        };
        let n = a.positions.len();
        let extra = b.positions.len() - n;
        if extra == 0 {
            assert_eq!(a, b);
            continue;
        }
        assert_eq!(&b.positions[..n], a.positions);
        assert_eq!(&b.normals[..n], a.normals);
        assert_eq!(&b.uv1[..n], a.uv1);
        assert_eq!(b.indices.len(), a.indices.len() + extra * 6);
        if let Some(s) = &b.skin {
            let prev = a.skin.as_ref().unwrap();
            assert_eq!(s.vertex_weights.len(), n + extra);
            assert_eq!(&s.vertex_weights[..n], prev.vertex_weights);
            assert_eq!(&s.vertex_joints[..n], prev.vertex_joints);
        }
        let group = match parts[i]["role"].as_str().unwrap() {
            "face" => 0,
            "hair" => 1,
            _ => 2,
        };
        spire_models::verify_edges(a, b, &mut max[group]);
        parts[i]["after"] =
            json!({"positions":b.positions,"normals":b.normals,"indices":b.indices});
    }
    assert!(
        max.iter()
            .zip([0.0015, 0.0025, 0.003])
            .all(|(m, b)| *m < b + 1e-6)
    );
    eprintln!("Added vertices (face/hair/cloth) {counts:?}, max offsets in metres {max:?}");
    serde_json::to_writer(std::io::stdout(), &demo).unwrap();
}
