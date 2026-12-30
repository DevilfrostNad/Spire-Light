//! Test KJK's actual importer, profile and resolver. Never load an installed game.
use std::env;
use std::fs;
use std::path::{Path, PathBuf};

use fmt_odyssey::{ResType, mdl::Model, texture::Texture, txi::Txi};
use mod_manager::{Paths, import};
use vfs::profile::{LayerKind, Profile, ProfileMount};
use vfs::resolver::{Resolver, TextureQuality};
use vfs::{DirIndex, Game};

fn mounted(install: &Path, lower: &Path, root: &Path, enabled: bool, reversed: bool) -> Resolver {
    let mut profile = Profile::from_toml(&format!(
        r#"schema_version = 1
name = "Control"
game = "k1"
[[layers]]
kind = "install"
name = "install"
[[layers]]
kind = "override"
name = "override"
enabled = false
[[layers]]
kind = "workshop"
name = "workshop"
enabled = false
[[layers]]
kind = "mod_folder"
name = "control"
path = "lower"
[[layers]]
kind = "mod_folder"
name = "characters"
path = "root"
enabled = {enabled}
"#
    ))
    .unwrap();
    profile.layers[3].path = Some(lower.to_owned());
    profile.layers[4].path = Some(root.to_owned());
    if reversed {
        profile.layers.swap(3, 4);
    }
    let index = DirIndex::build(install).unwrap();
    let mount = ProfileMount::stage(profile, None, install, None).unwrap();
    Resolver::open_with_profile(Game::Kotor1, &index, None, TextureQuality::High, &mount).unwrap()
}

fn run(folder: &Path, zip: &Path, tmp: &Path) {
    // The empty KEY V1 header contains no game assets or BIF entries.
    let install = tmp.join("base");
    let lower = tmp.join("control");
    fs::create_dir(&install).unwrap();
    fs::create_dir_all(lower.join("override")).unwrap();
    let mut key = [0u8; 64];
    key[..8].copy_from_slice(b"KEY V1  ");
    key[16..24].copy_from_slice(&[64, 0, 0, 0, 64, 0, 0, 0]);
    fs::write(install.join("chitin.key"), key).unwrap();
    let mut assets = Vec::new();
    let control = b"control bytes";
    // A lower loose TPC beats a higher loose TGA, even across folders.
    let conflict = tmp.join("conflict");
    fs::create_dir_all(conflict.join("Override")).unwrap();
    fs::write(conflict.join("Override/p_test.tga"), b"new").unwrap();
    fs::write(lower.join("override/p_test.tpc"), control).unwrap();
    let control_test = mounted(&install, &lower, &conflict, true, false);
    assert_eq!(
        control_test
            .find_any("p_test", &[ResType::TPC, ResType::TGA])
            .unwrap()
            .0,
        ResType::TPC
    );
    fs::remove_file(lower.join("override/p_test.tpc")).unwrap();
    let overrides = fs::read_dir(folder)
        .unwrap()
        .flatten()
        .find(|f| f.file_name().eq_ignore_ascii_case("override"))
        .unwrap()
        .path();
    for entry in fs::read_dir(overrides).unwrap() {
        let f = entry.unwrap();
        assert!(f.file_type().unwrap().is_file());
        let filename = f.file_name().to_str().unwrap().to_ascii_lowercase();
        let (stem, ext) = filename.rsplit_once('.').unwrap();
        assert!(matches!(ext, "mdl" | "mdx" | "tpc" | "tga" | "txi"));
        fs::write(lower.join("override").join(&filename), control).unwrap();
        assets.push((
            stem.to_owned(),
            ResType::from_extension(ext).unwrap(),
            f.path(),
        ));
    }
    assert!(!assets.is_empty());
    let paths = Paths::at(tmp.join("home"));
    for input in [folder, zip] {
        let found = import::inspect(&paths, input, import::Limits::default(), &mut |_| {}).unwrap();
        assert_eq!(found.kind.layer_kind(), LayerKind::ModFolder);
        if found.root.join("mod.toml").exists() {
            assert_eq!(found.game, Some(Game::Kotor1));
        }
        let on = mounted(&install, &lower, &found.root, true, false);
        let off = mounted(&install, &lower, &found.root, false, false);
        let swapped = mounted(&install, &lower, &found.root, true, true);
        for (resref, ty, path) in &assets {
            let resource = on.find(resref, *ty).unwrap();
            assert!(resource.is_mod());
            assert_eq!(resource.shadowed.len(), 1);
            let bytes = resource.location.read().unwrap();
            assert!(
                bytes == fs::read(path).unwrap() && bytes != control,
                "{resref}"
            );
            for resolver in [&off, &swapped] {
                assert!(resolver.find(resref, *ty).unwrap().location.read().unwrap() == control);
            }
            if *ty == ResType::MDL {
                let mdx = on
                    .find(resref, ResType::MDX)
                    .unwrap()
                    .location
                    .read()
                    .unwrap();
                let parsed = Model::parse(&bytes, &mdx).unwrap();
                assert!(
                    parsed
                        .nodes()
                        .iter()
                        .any(
                            |node| node.mesh.as_ref().is_some_and(|m| !m.faces.is_empty()
                                && m.positions.len() >= 3
                                && m.uv1.len() == m.positions.len())
                        )
                );
            }
            if *ty == ResType::MDX {
                assert!(on.find(resref, ResType::MDL).is_some());
            }
            if *ty == ResType::TXI {
                Txi::parse(&bytes);
            }
            if matches!(*ty, ResType::TPC | ResType::TGA) {
                let (kind, selected) = on.find_any(resref, &[ResType::TPC, ResType::TGA]).unwrap();
                assert_eq!(kind, *ty);
                assert!(selected.location.read().unwrap() == bytes);
                let texture = if *ty == ResType::TPC {
                    Texture::parse_tpc(&bytes)
                } else {
                    Texture::parse_tga(&bytes)
                }
                .unwrap();
                assert!(texture.layers[0][0].width > 0 && texture.layers[0][0].height > 0);
            }
        }
        let input_kind = if input == folder { "folder" } else { "ZIP" };
        println!(
            "PASS {input_kind} {:?} {} files. Parsed, enabled, disabled and reversed.",
            found.kind,
            assets.len()
        );
    }
    if folder.join("mod.toml").is_file() {
        round_trip(tmp, zip, &install, &assets);
    }
    assert_eq!(fs::read_dir(&install).unwrap().count(), 1);
    assert_eq!(fs::read(install.join("chitin.key")).unwrap(), key);
}

fn main() {
    let args: Vec<PathBuf> = env::args_os().skip(1).map(PathBuf::from).collect();
    run(&args[1], &args[2], &args[0]);
}
fn round_trip(tmp: &Path, zip: &Path, install: &Path, assets: &[(String, ResType, PathBuf)]) {
    use mod_manager::{At, Games, ModCommand, Request, Service, Target};
    let mut paths = Paths::at(tmp.join("manager"));
    paths.games = Games::Fixed(Default::default());
    let downloads = tmp.join("Downloads");
    fs::create_dir(&downloads).unwrap();
    paths.user_downloads = Some(downloads.clone());
    let input = downloads.join("pack.zip");
    fs::copy(zip, &input).unwrap();
    let service = Service::new(paths.clone());
    let apply = |cmd, dry_run| {
        let request = Request {
            commands: vec![cmd],
            target: Target {
                game: Some("k1".into()),
                profile: None,
            },
            dry_run,
            ..Default::default()
        };
        let r = service.apply(&request, &mut |_| {}).unwrap();
        assert!(r.ok && r.changed && r.pending.is_none());
        r
    };
    let add = |path| ModCommand::Add {
        path,
        option: None,
        off: false,
        at: At::End,
    };
    apply(
        ModCommand::ProfileNew {
            name: "Probe".into(),
            game: "k1".into(),
            from: None,
        },
        false,
    );
    apply(
        ModCommand::ProfileUse {
            slug: "probe".into(),
        },
        false,
    );
    let path = paths.profile("probe");
    let before = fs::read(&path).unwrap();
    let dry = apply(add(input.clone()), true);
    assert!(dry.dry_run);
    assert_eq!(before, fs::read(&path).unwrap());
    let r = apply(add(input), false);
    assert_eq!(dry.rev + 1, r.rev);
    let id = r.results[0]["mod"].as_str().unwrap();
    assert_eq!(id, "spire-light-characters");
    let check = |enabled| {
        let p = Profile::from_toml(&fs::read_to_string(&path).unwrap()).unwrap();
        assert_eq!(p.layers.len(), 4);
        let layer = &p.layers[3];
        assert_eq!(layer.name, id);
        assert_eq!(layer.enabled, enabled);
        let selected = layer.path.clone().unwrap();
        let mount = ProfileMount::stage(p, path.parent(), install, None).unwrap();
        let index = DirIndex::build(install).unwrap();
        let resolver =
            Resolver::open_with_profile(Game::Kotor1, &index, None, TextureQuality::High, &mount)
                .unwrap();
        for (resref, ty, file) in assets {
            let resource = resolver.find(resref, *ty);
            if enabled {
                assert!(resource.unwrap().location.read().unwrap() == fs::read(file).unwrap());
            } else {
                assert!(resource.is_none());
            }
        }
        selected
    };
    let initial = check(true);
    apply(ModCommand::Disable { name: id.into() }, false);
    assert_eq!(initial, check(false));
    // Install a synthetic second build with the same version into the temporary profile only.
    let next = downloads.join("update");
    let resources = next.join("Override");
    fs::create_dir_all(&resources).unwrap();
    fs::write(
        next.join("mod.toml"),
        format!(
            r#"[mod]
id = "{id}"
name = "Probe update"
version = "0.8.0"
game = "k1"
tier = 1
engine_api = "0.4"
redistributable = false
[capabilities]
assets = true
"#
        ),
    )
    .unwrap();
    for (_, _, file) in assets {
        fs::copy(file, resources.join(file.file_name().unwrap())).unwrap();
    }
    apply(add(next), false);
    let updated = check(false);
    assert_ne!(initial, updated);
    apply(ModCommand::Enable { name: id.into() }, false);
    assert_eq!(updated, check(true));
    println!(
        "Manager OK: dry run, ZIP install, disable, folder update while disabled, re-enable and resolve."
    );
}
