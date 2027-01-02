use spire_models::{
    DetailKind::{self, *},
    detail,
};

fn trial(ir: &mut ModelIr, kind: DetailKind) -> usize {
    detail(ir, kind, |_, _| false)
}

fn curved(name: &str, rigid: bool) -> ModelIr {
    let (mut ir, _) = pair();
    ir.name = name.to_string();
    let m = &mut ir.meshes[0];
    m.normals[0] = [-0.17, 0., 0.9854];
    m.normals[1] = [0.17, 0., 0.9854];
    if rigid {
        m.skin = None;
        m.skinned = false;
    }
    ir
}

fn verify(mut ir: ModelIr, kind: DetailKind, expected: bool, cap: f32, budget: usize) {
    let original = ir.clone();
    let n = trial(&mut ir, kind);
    assert_eq!(n > 0, expected, "{} {kind:?}", ir.name);
    assert!(n <= budget);
    let mut actual = 0;
    for (m, src) in ir.meshes.iter().zip(&original.meshes) {
        let start = src.positions.len();
        let delta = m.positions.len() - start;
        actual += delta;
        assert_eq!(&m.positions[..start], src.positions);
        assert_eq!(&m.normals[..start], src.normals);
        assert_eq!(&m.uv1[..start], src.uv1);
        assert_eq!(&m.uv2[..start], src.uv2);
        assert_eq!(m.indices.len(), src.indices.len() + delta * 6);
        if delta == 0 {
            assert_eq!(m.indices, src.indices);
            continue;
        }
        assert_eq!(m.uv1.len(), m.positions.len());
        assert_eq!(m.uv2.len(), m.positions.len());
        assert_eq!(m.normals.len(), m.positions.len());
        assert!(m.positions[start][2] > 0.0 && m.positions[start][2] <= cap + 1e-8);
        assert_eq!(m.uv1[start], [0.5, 0.5]);
        assert_eq!(m.uv2[start], [0.5, 1.]);
        if let Some(skin) = &m.skin {
            assert_eq!(skin.vertex_weights.len(), m.positions.len());
            assert_eq!(skin.vertex_joints.len(), m.positions.len());
            for v in start..m.positions.len() {
                assert_eq!(skin.vertex_weights[v], skin.vertex_weights[0]);
                assert_eq!(skin.vertex_joints[v], skin.vertex_joints[0]);
            }
        }
        for tri in m.indices.chunks_exact(3) {
            let at = |i: usize| Vec3::from_array(m.positions[tri[i] as usize]);
            assert!((at(1) - at(0)).cross(at(2) - at(0)).z > 0.);
        }
    }
    assert_eq!(actual, n);
}

fn main() {
    if std::env::args().nth(1).as_deref() == Some("metal") {
        metal();
        return;
    }
    if std::env::args().nth(1).as_deref() == Some("sample") {
        sample();
        return;
    }
    let mask: u8 = std::env::args().nth(1).unwrap().parse().unwrap();
    #[cfg(feature = "stock-gear")]
    gear_check::check(mask);
    #[cfg(feature = "stock-people")]
    assert_eq!(spire_models::stock_bodies_only(), mask & 32 != 0);
    #[cfg(feature = "stock-heads")]
    {
        use spire_models::{stock_head_pair, stock_heads_only};
        use vfs::resolver::Rank::{Directory, Key, Rim};
        assert_eq!(spire_models::people_enabled(), mask & 1 != 0);
        assert_eq!(stock_heads_only(), mask & 16 != 0);
        let key = Some((Key, "chitin.key"));
        let mdl = Some((Rim, "rims/chargen.rim"));
        let mdx = Some((Rim, "rims/chargendx.rim"));
        let loose = Some((Directory, "mod/example/override"));
        assert!(stock_head_pair(key, key));
        assert!(stock_head_pair(mdl, mdx));
        for (model, mesh) in [
            (key, loose), (loose, key), (loose, loose), (None, key), (mdl, None),
            (None, None), (key, None), (None, mdx), (loose, mdx), (mdl, loose),
            (mdl, mdl), (mdx, mdx), (Some((Directory, "rims/chargen.rim")), mdx),
            (key, mdx), (mdl, key), (mdx, mdl), (Some((Directory, "chitin.key")), key),
            (Some((Key, "other.key")), key), (mdl, Some((Rim, "other.rim"))),
        ] {
            assert!(!stock_head_pair(model, mesh));
        }
    }
    let people = mask & 1 != 0;
    let armor = mask & 2 != 0;
    let weapons = mask & 4 != 0;
    let droids = mask & 8 != 0;
    let (mut body, mut head) = pair();
    verify(head.clone(), Head, people, 0.0025, 5120);
    verify(body.clone(), Body, people, 0.0025, 3072);
    if people {
        assert!(trial(&mut head, Head) > 2);
        assert!(trial(&mut body, Body) > 1);
    }
    for name in ["N_RepSold", "N_RepSold_F", "PFBBL"] {
        let mut ir = curved(name, false);
        ir.nodes[2] = node("LForearm_g");
        verify(ir, Body, people, 0.0025, 3072);
    }
    for name in ["PMBCM", "PFBDM", "PFBHS", "N_SithSoldier"] {
        verify(curved(name, false), Body, armor, 0.0008, 2048);
    }
    for name in [
        "W_BlstrPstl_001",
        "w_blstrcrbn_005",
        "w_shortswrd_001",
        "w_vbroswrd_002",
    ] {
        verify(curved(name, true), Weapon, weapons, 0.00045, 768);
    }
    for name in ["P_T3M3", "P_HK47", "C_DrdProt", "c_drdwar"] {
        for rigid in [true, false] {
            verify(curved(name, rigid), Droid, droids, 0.0007, 2048);
        }
    }
    if mask & 15 != 15 {
        return;
    }
    for (name, kind) in [
        ("p_t3m4", Droid),
        ("C_Other", Droid),
        ("W_Lghtsbr_001", Weapon),
        ("W_BlstrPstl_001x", Weapon),
        ("w_shortswrd_001", Body),
        ("PMBIM", Body),
        ("p_hk47", Body),
        ("PFBMM", Body),
    ] {
        verify(curved(name, true), kind, false, 0., 0);
    }
    let weapon = || curved("w_blstrrfl_001", true);
    for name in [
        "muzzle", "blade01", "hook", "fx01", "l_eye", "screen", "lens", "Glow1",
    ] {
        let mut gun = weapon();
        gun.nodes[4] = node(name);
        verify(gun, Weapon, false, 0., 0);
    }
    let mut heavy = weapon();
    heavy.meshes = vec![heavy.meshes[0].clone(); 800];
    assert_eq!(trial(&mut heavy, Weapon), 768);
    let mut large = weapon();
    large.meshes = vec![large.meshes[0].clone(); 4097];
    assert_eq!(trial(&mut large, Weapon), 0);
    let mut plate = curved("PMBCM", false);
    assert_eq!(detail(&mut plate, Body, |i, node| i == 0 && node == 4), 0);
    plate.meshes[0]
        .skin
        .as_mut()
        .unwrap()
        .vertex_weights
        .fill([0.5, 0.5, 0., 0.]);
    verify(plate, Body, false, 0., 0);
    let mut finger = curved("n_repsold", false);
    finger.nodes[2] = node("lafngrb_g");
    verify(finger, Body, false, 0., 0);
    let mut face = pair().1;
    face.meshes.truncate(1);
    face.meshes[0].skin.as_mut().unwrap().vertex_weights[0] = [0., 1., 0., 0.];
    verify(face, Head, false, 0., 0);
    for case in 0..14 {
        let mut gun = weapon();
        let m = &mut gun.meshes[0];
        match case {
            0 => m.normals.fill([0., 0., 1.]),
            1 => m.normals = mesh().normals, // too sharp for metal
            2 => m.positions[3][2] = 0.02,
            3 => m.indices.truncate(3),       // unpaired boundary
            4 => m.indices.extend([0, 1, 2]), // non-manifold
            5 => m.uv1[0][0] = f32::NAN,
            6 => m.alpha = 0.5,
            7 => m.self_illum = [1., 0., 0.],
            8 => m.referenced = true,
            9 => m.texture = None,
            10 => m.transparency_hint = 1,
            11 => m.indices[3] = 10,
            12 => m.skinned = true,
            _ => m.uv2.truncate(3),
        }
        assert_eq!(trial(&mut gun, Weapon), 0, "case {case}");
    }
}

// The two paths below are absolute in the viewer's source.
#[cfg(feature = "stock-gear")]
use gear_check::{loose_parts, weapons};

#[cfg(feature = "stock-gear")]
mod gear_check {
    use super::{ModelIr, curved, pair, spire_models};
    use std::sync::LazyLock;
    use vfs::resolver::Rank;

    #[derive(Clone, Copy, PartialEq)]
    enum Game { Kotor1, Kotor2 }
    enum ResType { MDL, MDX }
    struct Layer { rank: Rank, name: String }
    struct File { layer: Layer }
    struct Resolver { game: Game, original: File, external: File }

    impl Resolver {
        fn find(&self, name: &str, part: ResType) -> Option<&File> {
            use ResType::*;
            match (name, part) {
                ("stock", _) | ("mod-mdl", MDX) | ("mod-mdx", MDL) => Some(&self.original),
                ("mod-mdl", MDL) | ("mod-mdx", MDX) => Some(&self.external),
                _ => None,
            }
        }
    }

    struct Placed { ir: ModelIr, envmap: Option<()> }
    type BladeSpec = ();
    type Arms = ();
    pub(crate) mod weapons {
        pub struct Sabers;
        // Simulate JA replacing the first hilt but retaining its KOTOR name.
        pub(super) fn arm(
            models: &mut [super::Placed], _: &mut Vec<()>, _: [Option<usize>; 2],
            sabers: [Option<bool>; 2], _: &Sabers, _: &mut Vec<String>,
        ) {
            if sabers[0] == Some(true) {
                models[0].ir.id = 99;
            }
        }
    }
    pub(crate) mod loose_parts {
        pub struct Lock { pub mesh_node: usize }
        pub struct Hair { pub locks: Vec<Lock> }
        pub struct Sheet { pub meshes: Vec<usize> }
        pub struct Model { pub hair: Option<Hair> }
        impl Model {
            pub fn sheet(&self) -> Option<&Sheet> { None }
        }
    }
    mod asset_ja {
        pub mod rig {
            pub fn is_humanoid(_: &crate::ModelIr) -> bool { true }
        }
    }
    include!("gear.rs");

    fn grew(model: &Placed) -> bool {
        model.ir.meshes[0].positions.len() > 4
    }

    pub(super) fn check(mask: u8) {
        let resolver = Resolver {
            game: Game::Kotor1,
            original: File { layer: Layer { rank: Rank::Key, name: "chitin.key".into() } },
            external: File { layer: Layer { rank: Rank::Directory, name: "Override".into() } },
        };
        let stock_only = mask & 64 != 0;
        let armed = mask & 4 != 0;
        assert_eq!(stock_weapons_only(), stock_only && armed);
        // Requested names intentionally differ from the internal MDL names.
        for request in ["stock", "mod-mdl", "mod-mdx", "missing"] {
            let original = request == "stock";
            let refine_body = original || mask & 32 == 0;
            let refine_head = original || mask & 16 == 0;
            for (name, group, rigid) in [("PMBCM", 2, false), ("c_drdwar", 8, true)] {
                let mut actor = [Placed { ir: curved(name, rigid), envmap: Some(()) }];
                spire_detail(&resolver, request, None, &mut actor, None);
                assert_eq!(grew(&actor[0]), refine_body && mask & group != 0, "{request} {name}");
            }
            // A replacement body must never cancel an unrelated stock head,
            // and the inverse must work too, including older selective modes.
            for (body, head, b, h) in [
                (request, "stock", refine_body, true),
                ("stock", request, true, refine_head),
            ] {
                let (torso, face) = pair();
                let mut actor = [
                    Placed { ir: torso, envmap: Some(()) },
                    Placed { ir: face, envmap: Some(()) },
                ];
                spire_detail(&resolver, body, Some(head), &mut actor, None);
                assert_eq!(grew(&actor[0]), b && mask & 1 != 0);
                assert_eq!(grew(&actor[1]), h && mask & 1 != 0);
            }
            for (replacement, ja) in [(false, false), (true, false), (false, true)] {
                let gun = |id| {
                    let mut ir = curved("W_BlstrPstl_001", true);
                    ir.id = id;
                    Placed { ir, envmap: None }
                };
                let mut held = [gun(15), gun(16)];
                let proof = [
                    spire_weapon_id(&resolver, request, &held[0].ir),
                    spire_weapon_id(&resolver, "stock", &held[1].ir),
                ];
                if replacement {
                    held[0] = gun(17);
                }
                arm_for_scene(
                    (Some(Game::Kotor1), proof), &mut held, &mut vec![], [Some(0), Some(1)],
                    [Some(ja), None], &weapons::Sabers, &mut vec![],
                );
                let allowed = !stock_only || original && !replacement;
                assert_eq!(grew(&held[0]), armed && !ja && allowed, "{request} swap={replacement} ja={ja}");
                assert_eq!(grew(&held[1]), armed);
            }
        }
        assert!(!spire_models::same_weapon(0, 0, Some(0)));
        assert!(!spire_models::same_weapon(15, 99, Some(15)));
    }
}
