// Loaded only by check_selection.py --demo, outside the engine.
use super::{Mat4, UVec4, Vec3, Vec4, VolLight, VolumetricState, cull_volumetrics, spire};

#[test]
fn interactive_model_matches_the_renderer() {
    let mut lines = include_str!("demo.txt").lines();
    let mut sources = Vec::new();
    for _ in 0..59 {
        let v = lines
            .next()
            .unwrap()
            .split_whitespace()
            .map(|s| s.parse::<f32>().unwrap())
            .collect::<Vec<_>>();
        let rgb = Vec3::splat(v[3]);
        let luma = rgb.x * 0.299 + rgb.y * 0.587 + rgb.z * 0.114;
        sources.push((
            luma,
            VolLight {
                pos_radius: Vec4::new(v[0], 0.0, -v[1], v[2]),
                color_strength: rgb.extend(0.0),
                aim_cone: Vec4::ZERO,
            },
        ));
    }
    let proj = Mat4::from_cols(Vec4::X, Vec4::Y * (16.0 / 9.0), Vec4::NEG_W, Vec4::Z * 0.1);
    let bounds = UVec4::new(0, 0, 1280, 720);
    let mut scratch = Vec::new();
    for budget in [10, 16] {
        let mut totals = [0; 2];
        let mut minimum = [budget; 2];
        let mut maximum = [0; 2];
        for yaw in 0..=180 {
            let world = Mat4::from_rotation_y(-(yaw as f32).to_radians());
            let eye = spire::Eye {
                position: Vec3::ZERO,
                forward: world.transform_vector3(Vec3::NEG_Z),
                view_from_world: world.inverse(),
                frustum: spire::Frustum::new(proj),
            };
            for (i, early) in [false, true].iter().enumerate() {
                let mut state = VolumetricState::default();
                let c = spire::select(
                    &sources,
                    &eye,
                    *early,
                    budget,
                    &mut scratch,
                    &mut state.lights,
                );
                state.light_count = c.selected as u32;
                let late = cull_volumetrics(&state, world, proj, bounds);
                if yaw == 0 {
                    let quality = if budget == 10 { 1 } else { 2 };
                    let dir = std::path::Path::new(env!("CARGO_MANIFEST_DIR"));
                    for (name, plan) in [("cull", Some(&late)), ("raw", None)] {
                        let data =
                            super::pack_uniform(&state, plan, Vec3::ZERO, bounds, 0, 1.0, quality);
                        std::fs::write(dir.join(format!("{budget}-{i}-{name}.bin")), data).unwrap();
                    }
                }
                let mut values = lines
                    .next()
                    .unwrap()
                    .split_whitespace()
                    .map(|s| s.parse::<usize>().unwrap());
                let expected = values.next().unwrap();
                let slots: Vec<_> = values.collect();
                assert_eq!(
                    late.lights.len(),
                    expected,
                    "late cull at {yaw} / {budget} / {early}"
                );
                assert_eq!(c.visible, expected);
                assert_eq!(c.selected, slots.len());
                for (j, index) in slots.iter().enumerate() {
                    assert_eq!(
                        state.lights[j].pos_radius, sources[*index].1.pos_radius,
                        "slot {j} at {yaw} / {budget} / {early}"
                    );
                }
                minimum[i] = minimum[i].min(c.visible);
                maximum[i] = maximum[i].max(c.visible);
                totals[i] += c.visible;
            }
        }
        println!(
            "budget={budget} min={minimum:?} max={maximum:?} totals={totals:?} over 181 angles"
        );
    }
    assert!(lines.next().is_none());
}
