use std::sync::LazyLock;
use vfs::Game;

fn main() {
    let enabled = std::env::args().nth(1).as_deref() == Some("on");
    let actor = WornEnvMap::for_actor(None, Game::Kotor1, false);
    let check = |ir: &ModelIr, i: usize, class: u32| {
        let mesh = &ir.meshes[i];
        let before = mesh.clone();
        let actual = actor.spire_portrait(ir, mesh);
        assert_eq!(
            actual,
            if enabled { class } else { 0 },
            "model {} / texture {:?} / node {}",
            ir.name,
            mesh.texture,
            mesh.node
        );
        assert_eq!(mesh, &before);
        for (game, hologram) in [
            (Game::Kotor2, false),
            (Game::JediAcademy, false),
            (Game::Kotor1, true),
        ] {
            assert_eq!(
                WornEnvMap::for_actor(None, game, hologram).spire_portrait(ir, mesh),
                0
            );
        }
    };
    let (mut body, mut head) = pair();
    for (model, texture) in [
        ("N_TraskH", "n_traskh"),
        ("p_CarthH", "p_carthh01"),
        ("p_bastilah", "P_BastilaH04"),
    ] {
        head.name = model.into();
        head.meshes[0].texture = Some(texture.into());
        head.meshes[1].texture = Some(texture.into());
        check(&head, 0, 1);
        check(&head, 1, 4);
    }
    // K1 alignment changes the texture on textured parts, not the MDL name.
    for gender in ["M", "F"] {
        for kind in ["A", "B", "C"] {
            for number in 1..=5 {
                head.name = format!("P{gender}H{kind}0{number}");
                for suffix in ["", "D1", "D2", "D3", "D"] {
                    let tex = format!("{}{suffix}", head.name.to_ascii_lowercase());
                    head.meshes[0].texture = Some(tex.clone());
                    head.meshes[1].texture = Some(tex);
                    check(&head, 0, 1);
                    check(&head, 1, 4);
                }
            }
        }
    }
    for (model, texture) in [
        ("other", "n_traskh"),
        ("n_traskh", "repaint"),
        ("p_bastilah", "p_carthh01"),
        ("p_carthh", "p_carthh02"),
        ("pmha01", "pfha01"),
        ("pmha01", "pmha02d"),
        ("pmha01", "pmha01d4"),
        ("pmha01", "pmha01_rm"),
        ("pmha06", "pmha06"),
        ("pmha00", "pmha00"),
        ("pfhd01", "pfhd01"),
        ("pmhc04d1", "pmhc04d1"),
    ] {
        head.name = model.into();
        head.meshes[0].texture = Some(texture.into());
        head.meshes[1].texture = Some(texture.into());
        check(&head, 0, 0);
        check(&head, 1, 0);
    }
    head.name = "p_carthh".into();
    for mesh in &mut head.meshes {
        mesh.texture = Some("p_carthh01".into());
    }
    // Eye attachment nodes on an ordinary talking face do not imply an eye mesh.
    head.nodes
        .extend([node("eyela"), node("eyera"), node("f_rlweye_g")]);
    let jaw = [0.7, 0.3, 0., 0.];
    head.meshes[0].skin.as_mut().unwrap().vertex_weights[0] = jaw;
    head.nodes[4].name = "Mesh42".into();
    check(&head, 0, 1);
    for name in [
        "eyela",
        "eyes",
        "eye_l",
        "eyeball",
        "hair03",
        "mouth",
        "jaw",
        "gums",
        "f_llweye_g",
        "f_rlweye_g",
        "eyellid",
        "eyerlid",
        "eyelash",
        "eyebrow",
        "f_rbrw_g",
        "lash01",
        "teeth",
        "tongue",
        "lip",
        "visor",
        "helmet",
        "mask",
        "beard",
        "facialHair",
    ] {
        head.nodes[4].name = name.into();
        check(&head, 0, 0);
    }
    head.meshes[0].skin = Some(skin(4, false));
    head.nodes[4].name = "unidentified".into();
    check(&head, 0, 0);
    // Standalone rigid eyes and eyes driven by the eye bones.
    for name in ["EyeLA", "eyeRA", "eyes", "eyeball_l", "eye_r"] {
        head.nodes[5].name = name.into();
        check(&head, 1, 3);
    }
    head.nodes[4].name = "eyes".into();
    head.meshes[0].skin.as_mut().unwrap().joints = vec![6, 7];
    check(&head, 0, 3);
    head.meshes[0].skin.as_mut().unwrap().joints[0] = 8;
    check(&head, 0, 0);
    for name in [
        "eyellid",
        "eyerlid",
        "f_rlweye_g",
        "lash",
        "eyebrow",
        "hairTie",
        "hairLip",
        "mouth",
        "face",
    ] {
        head.nodes[5].name = name.into();
        check(&head, 1, 0);
    }
    head.meshes[0].skin = Some(skin(4, false));
    head.nodes[4].name = "Hair01".into();
    check(&head, 0, 4);
    head.nodes[5].name = "HAIR02".into();
    head.meshes[1].dangly = Some(DanglyIr {
        displacement: 0.1,
        tightness: 0.5,
        period: 0.3,
        constraints: vec![0.; 4],
        rest: head.meshes[1].positions.clone(),
    });
    check(&head, 1, 4);
    head.nodes[5].name = "eyela".into();
    check(&head, 1, 0);
    head.nodes[5].name = "HAIR02".into();
    for i in [0, 1] {
        let good = head.meshes[i].clone();
        for change in 0..9 {
            let m = &mut head.meshes[i];
            match change {
                0 => m.alpha = 0.6,
                1 => m.self_illum = [0.1; 3],
                2 => m.referenced = true,
                3 => m.lightmap = Some("light".into()),
                4 => m.uv_scroll = Some([0.1; 2]),
                5 => m.transparency_hint = 1,
                6 => m.skinned = !m.skinned,
                7 => m.texture = None,
                _ => m.node = usize::MAX,
            }
            check(&head, i, 0);
            head.meshes[i] = good.clone();
        }
    }
    for (model, texture) in [
        ("N_RepSold", "N_REPSOLD01"),
        ("n_repsold_f", "N_RepSold_F01"),
    ] {
        body.name = model.into();
        body.meshes[0].texture = Some(texture.into());
        check(&body, 0, 2);
        body.name = "other".into();
        check(&body, 0, 0);
    }
    body.name = "N_RepSold".into();
    check(&body, 0, 0);
    body.meshes[0].texture = Some("n_repsold01".into());
    body.meshes[0].alpha = 0.6;
    check(&body, 0, 0);
    body.meshes[0].alpha = 1.0;
    body.meshes[0].self_illum = [0.1; 3];
    check(&body, 0, 0);
}
