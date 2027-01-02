            // Wind-driven whitecaps on open ocean. Keep swash, seawalls and
            // the horizon clear. A sharp crest has a low spectrum A (-|k|H).
            if linear_output && !is_shore_mat && normal.y > 0.85 {
                let spire_offshore = smoothstep(8.0, 17.5, sdf.shore_dist)
                    * smoothstep(5.2, 9.0, sdf.cliff_dist);
                let spire_visible = smoothstep(0.012, 0.12, v_dir.y)
                    * (1.0 - smoothstep(90.0, 240.0, cam_dist));
                let spire_peak = ws.height + 0.20 * (0.5 - ws.crest);
                let spire_gust = mix(0.25, 1.0, smoothstep(0.52, 1.12, ws.wind));
                let spire_breaking = spire_offshore * spire_visible * spire_gust
                    * smoothstep(0.575, 0.735, spire_peak);
                if spire_breaking > 0.002 {
                    // Follow the 32 m swell's world-space drift. The two
                    // mip-filtered samples use the same clock as the waves.
                    let spire_lace = sample_cellular_foam(
                        in.world_position.xz, vec2<f32>(-0.976, -0.218), 0.787, water_time, cam_dist,
                    );
                    let spire_density = smoothstep(0.22, 0.72, spire_lace.y * 0.64 + spire_lace.z * 0.72);
                    // Stay below the 0.48 SSR cutoff. Use the existing foam light.
                    foam = max(foam, 0.24 * spire_breaking * mix(0.06, 1.0, spire_density));
                }
            }
