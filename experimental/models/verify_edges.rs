// Appended to the copy in the temporary test crate only.
pub(super) fn verify_edges(a: &MeshIr, b: &MeshIr, max: &mut f32) {
    let mut edges = BTreeMap::<Edge, (usize, i32)>::new();
    let mut source = BTreeMap::new();
    for &[i, j, k] in a.indices.as_chunks::<3>().0 {
        for (u, v) in [(i, j), (j, k), (k, i)] {
            source.insert(key(u, v), ());
        }
    }
    let mut links = vec![vec![]; b.positions.len()];
    for &[i, j, k] in b.indices.as_chunks::<3>().0 {
        for (u, v) in [(i, j), (j, k), (k, i)] {
            let edge = edges.entry(key(u, v)).or_default();
            edge.0 += 1;
            edge.1 += if u < v { 1 } else { -1 };
            links[u as usize].push(v);
        }
    }
    let n = a.positions.len();
    let mut segments = BTreeMap::new();
    for (idx, adjacent) in links.iter().enumerate().skip(n) {
        let v = idx as u32;
        let mut found = false;
        for &i in adjacent {
            for &j in adjacent {
                if i >= j
                    || j as usize >= n
                    || !source.contains_key(&(i, j))
                    || edges.contains_key(&(i, j))
                {
                    continue;
                }
                let delta = point(b, v) - (point(a, i) + point(a, j)) * 0.5;
                let uv = [0, 1].map(|d| (a.uv1[i as usize][d] + a.uv1[j as usize][d]) * 0.5);
                if delta.length() > 0.003001 || b.uv1[idx] != uv {
                    continue;
                }
                assert_eq!(edges[&key(i, v)], (2, 0));
                assert_eq!(edges[&key(j, v)], (2, 0));
                assert!(segments.insert((i, j), v).is_none());
                *max = max.max(delta.length());
                assert!((Vec3::from_array(b.normals[idx]).length() - 1.0).abs() < 1e-5);
                if let Some(s) = &b.skin {
                    for u in [i, j] {
                        assert_eq!(s.vertex_weights[u as usize], s.vertex_weights[idx]);
                        assert_eq!(s.vertex_joints[u as usize], s.vertex_joints[idx]);
                    }
                }
                found = true;
            }
        }
        assert!(found);
    }
    for (key, _) in source {
        assert!(edges.contains_key(&key) ^ segments.contains_key(&key));
    }
}
