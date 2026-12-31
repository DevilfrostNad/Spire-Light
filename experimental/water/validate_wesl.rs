// KJK 0.26.1 WESL link and Naga validation. Use validate_wesl.py.
// No game assets or running renderer are required.
use bevy_asset::{AssetId, uuid::Uuid};
use bevy_shader::{Shader, ShaderCache, ShaderCacheSource, ShaderDefVal};
use std::collections::BTreeMap;
use std::fs;
use std::path::Path;

fn flags(s: &str) -> Vec<ShaderDefVal> {
    s.split_whitespace()
        .map(|name| match name.split_once('=') {
            Some((k, v)) => ShaderDefVal::UInt(k.to_owned().into(), v.parse().unwrap()),
            None => ShaderDefVal::Bool(name.to_owned().into(), true),
        })
        .collect()
}

fn add(files: &mut BTreeMap<String, String>, package: &str, root: &Path, path: &Path) {
    if path.is_dir() {
        for entry in fs::read_dir(path).unwrap() {
            add(files, package, root, &entry.unwrap().path());
        }
    } else if path.extension().is_some_and(|v| v == "wesl") {
        let name = path
            .strip_prefix(root)
            .unwrap()
            .to_string_lossy()
            .replace('\\', "/");
        files.insert(
            format!("embedded://{package}/{name}"),
            fs::read_to_string(path).unwrap(),
        );
    }
}

fn main() {
    let root = std::env::args_os().nth(1).expect("KJK root");
    let core = std::env::args_os().nth(2).expect("bevy_core_pipeline src");
    let root = Path::new(&root);
    let mut files = BTreeMap::new();
    for (name, path) in [
        ("kjk", root.join("crates/game_render/src")),
        ("bevy_render", root.join("third_party/bevy_render/src")),
        (
            "bevy_pbr",
            root.join("crates/approved_tests/tests/bevy_shaders/bevy_pbr"),
        ),
    ] {
        add(&mut files, name, &path, &path);
    }
    let tone = root.join("crates/game/src");
    add(&mut files, "kjk", &tone, &tone.join("tone.wesl"));
    let grass = root.join("crates/game_grass/src");
    let check_all = std::env::args_os().nth(3).as_deref() == Some(std::ffi::OsStr::new("all"));
    if check_all {
        add(&mut files, "kjk", &grass, &grass.join("grass.wesl"));
    }
    let core = Path::new(&core);
    add(
        &mut files,
        "bevy_core_pipeline",
        core,
        &core.join("fullscreen_vertex_shader.wesl"),
    );
    let mut cache: ShaderCache<String, ()> = ShaderCache::new((), |_, source, _| match source {
        ShaderCacheSource::Wgsl(code) => Ok(code),
        ShaderCacheSource::SpirV(_) => panic!("Unexpected SPIR-V"),
    });
    let mut ids = BTreeMap::new();
    for (n, (name, text)) in files.into_iter().enumerate() {
        let id = AssetId::<Shader>::Uuid {
            uuid: Uuid::from_u128(n as u128 + 1),
        };
        let mut shader = Shader::from_wesl(text, name.clone());
        shader.shader_defs = flags(
            "AVAILABLE_STORAGE_BUFFER_BINDINGS=8 AVAILABLE_STORAGE_BUFFER_BINDINGS__GE_3 AVAILABLE_STORAGE_BUFFER_BINDINGS__GE_6 MAX_DIRECTIONAL_LIGHTS=10 MAX_CASCADES_PER_LIGHT=4 MAX_RECT_LIGHTS=8",
        );
        cache.set_shader(id, shader);
        ids.insert(name, id);
    }
    let mut tested = 0;
    let mut failures = 0;
    let mut check = |root: &str, defs: &str, required: &str| {
        let index = tested;
        tested += 1;
        let id = ids[&format!("embedded://kjk/{root}.wesl")];
        let result = cache
            .get(index, id, &flags(defs))
            .map_err(|e| format!("{e}"))
            .and_then(|code| {
                let module =
                    naga::front::wgsl::parse_str(&code).map_err(|e| e.emit_to_string(&code))?;
                naga::valid::Validator::new(
                    naga::valid::ValidationFlags::all(),
                    naga::valid::Capabilities::all(),
                )
                .validate(&module)
                .map_err(|e| e.emit_to_string(&code))?;
                if !code.contains(required) {
                    return Err(format!("Missing required symbol {required}"));
                }
                if module.entry_points.is_empty() {
                    return Err(String::from("Missing entry point"));
                }
                Ok(module.entry_points.len())
            });
        match result {
            Ok(n) => println!("ok {index} {root} {n} entry points {defs}"),
            Err(e) => {
                failures += 1;
                eprintln!("FAIL {index} {root} {defs}\n{e}");
            }
        }
    };
    let edges = std::env::args_os().nth(4).as_deref() == Some(std::ffi::OsStr::new("edges"));
    for combination in 0..32 {
        let keys = [
            "SSR_HALF_TRACE",
            "SS_OPT",
            "SSR_SURROUNDINGS",
            "RAIN_RINGS",
            "RAY_QUERIES",
        ];
        let set = keys
            .iter()
            .enumerate()
            .filter_map(|(i, k)| (combination & (1 << i) != 0).then_some(*k))
            .collect::<Vec<_>>()
            .join(" ");
        check("ssr", &set, "spire_ocean_normal");
        if edges {
            check("ssr", &format!("{set} SPIRE_SSR_EDGES"), "spire_hit_colour");
        }
    }
    for variant in ["SSR_HALF_COMPOSITE", "SSR_HALF_COMPOSITE SS_OPT"] {
        check("ssr", variant, "composite_half");
    }
    let room = "DEPTH_PREPASS ENHANCED_LIGHTING FITTED_LIGHTS MATERIAL_BIND_GROUP=3 MESH_PIPELINE SS_OPT TILED_LIGHTS VERTEX_COLORS VERTEX_OUTPUT_INSTANCE_INDEX VERTEX_UVS_A VERTEX_UVS_B HAS_DIR_LIGHTMAP_TEX HAS_LIGHTMAP_TEX HAS_PBR_RM_TEX ROOM_SURFACE SHADOWED_SURFACE SLOT_TINT";
    if edges {
        // Older checkouts also support --edges. Exercise both definitions
        // whenever the guard has been applied to the combined player.
        check("legacy_blend", "", "fragment_reactive");
        if fs::read_to_string(root.join("crates/game_render/src/legacy_blend.wesl"))
            .unwrap()
            .contains("SPIRE_LAYER_GUARD")
        {
            check("legacy_blend", "SPIRE_LAYER_GUARD", "spire_layer_intact");
        }
        for defs in [room.to_string(), room.replace(" SS_OPT", "")] {
            for extra in ["", "RAY_QUERIES"] {
                check(
                    "odyssey",
                    &format!("{defs} {extra} SPIRE_CONTACT_EDGES"),
                    "spire_contact_weight",
                );
            }
        }
    }
    for variant in [
        "PLAIN_UNLIT_SURFACE",
        "DETAIL_NORMAL",
        "WATER_SURFACE",
        "WATER_SURFACE DETAIL_NORMAL",
        "WATER_SURFACE DETAIL_NORMAL RAY_QUERIES",
        "WATER_SURFACE DETAIL_NORMAL MATERIAL_WEATHER WET_SURFACE",
        "WATER_SURFACE DETAIL_NORMAL SCREEN_SPACE_AMBIENT_OCCLUSION OCCLUDED AO_LIGHTMAP_PERMILLE=600 AO_CONTACT_PERMILLE=400",
        "WATER_SURFACE MODERN_WATER VIEW_TRANSMISSION_TEXTURE",
        "WATER_SURFACE MODERN_WATER VIEW_TRANSMISSION_TEXTURE DETAIL_NORMAL",
        "WATER_SURFACE MODERN_WATER VIEW_TRANSMISSION_TEXTURE SRC_ALPHA_BLEND TRANSPARENT_SURFACE",
    ] {
        check(
            "odyssey",
            &format!("{room} {variant}"),
            if variant.contains("WATER_SURFACE") && variant.contains("DETAIL_NORMAL") {
                "spire_filtered_normal"
            } else if variant.contains("WATER_SURFACE") {
                "spire_ocean_time"
            } else {
                ""
            },
        );
    }
    for variant in [
        "",
        "DETAIL_NORMAL",
        "WATER_SURFACE",
        "WATER_SURFACE DETAIL_NORMAL",
        "WATER_SURFACE DETAIL_NORMAL FITTED_LIGHTS RAY_QUERIES",
    ] {
        check(
            "odyssey",
            &format!(
                "DEPTH_PREPASS ENHANCED_LIGHTING MATERIAL_BIND_GROUP=3 MESH_PIPELINE VERTEX_OUTPUT_INSTANCE_INDEX VERTEX_UVS_A VERTEX_NORMALS ROOM_SURFACE {variant}"
            ),
            if variant.contains("WATER_SURFACE") && variant.contains("DETAIL_NORMAL") {
                "spire_filtered_normal"
            } else if variant.contains("WATER_SURFACE") {
                "spire_ocean_time"
            } else {
                ""
            },
        );
    }
    check(
        "odyssey",
        "DEPTH_PREPASS MATERIAL_BIND_GROUP=3 MESH_PIPELINE VERTEX_OUTPUT_INSTANCE_INDEX VERTEX_UVS_A VERTEX_NORMALS ROOM_SURFACE WATER_SURFACE MODERN_WATER VIEW_TRANSMISSION_TEXTURE",
        "",
    );
    if check_all {
        let actor = "DEPTH_PREPASS ENHANCED_LIGHTING MATERIAL_BIND_GROUP=3 MESH_PIPELINE VERTEX_OUTPUT_INSTANCE_INDEX VERTEX_UVS_A VERTEX_NORMALS NON_ROOM_SURFACE";
        for variant in [
            "",
            "RAY_QUERIES",
            "FITTED_LIGHTS",
            "FITTED_LIGHTS RAY_QUERIES",
        ] {
            check("odyssey", &format!("{actor} {variant}"), "indirect_axes");
        }
        for variant in [
            "",
            "GRASS_VERTEX_LIT",
            "PREPASS_PIPELINE",
            "PREPASS_PIPELINE MOTION_VECTOR_PREPASS",
            "PREPASS_PIPELINE MOTION_VECTOR_PREPASS GRASS_VERTEX_LIT",
            "NORMAL_PREPASS GRASS_VERTEX_LIT",
        ] {
            check(
                "grass",
                &format!("MATERIAL_BIND_GROUP=3 MESH_PIPELINE {variant}"),
                if variant.contains("PREPASS_PIPELINE") {
                    "spire_far2"
                } else {
                    "spire_fog"
                },
            );
        }
    }
    println!("Passed {} of {tested} variants", tested - failures);
    if failures != 0 {
        std::process::exit(1);
    }
}
