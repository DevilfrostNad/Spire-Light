"""Compare fixed-rate KJK films in local run folders. Emit aggregate counts only."""
import argparse
import json
from pathlib import Path

import numpy as np


WIDTH, HEIGHT, FPS, FRAMES = 1280, 720, 24, 168
MODULES = {"bay": "manm26aa", "isle": "unk_m41aa", "passage": "tar_m02ae"}


def require(ok, message):
    if not ok:
        raise ValueError(message)


def poses(csv):
    a = np.loadtxt(csv, delimiter=",", skiprows=1, ndmin=2)
    require(a.shape[1] == 9 and np.isfinite(a).all(), "Bad camera trace")
    steady = np.flatnonzero(abs(a[:, 1] - 1 / FPS) < 0.00006)
    runs = [r for r in np.split(steady, np.where(np.diff(steady) != 1)[0] + 1) if len(r) >= FRAMES]
    require(len(runs) == 1 and len(runs[0]) == FRAMES, "Expected a unique fixed-rate camera path")
    data = a[runs[0], 2:]
    require(np.all(data[:, -1] == 75) and np.allclose(np.linalg.norm(data[:, 3:6], axis=1), 1, atol=1e-5)
            and np.max(np.ptp(data, axis=0)) > 0.1, "Missing camera motion or wrong field of view")
    return data


def clip(folder, route, tier, enabled):
    # The caller selects each isolated run. Never follow paths named by a report.
    paths = list(folder.glob("home/logs/*/pan.rgb"))
    require(len(paths) == 1, "Expected one captured film")
    path = paths[0]
    require(path.stat().st_size == FRAMES * WIDTH * HEIGHT * 3, "Incomplete RGB film")
    times = path.with_suffix(".txt").read_text(encoding="ascii").splitlines()
    require(times == ["1280x720", *(str(i * 1000 // FPS) for i in range(FRAMES))], "Bad frame clock")
    camera = poses(folder / "camera.csv")
    recipe = Path(__file__).with_name(route + ".path").read_text(encoding="ascii").strip()
    require((folder / "route.path").read_text(encoding="ascii").strip() == recipe, "Wrong route file")
    start = recipe.splitlines()[0].split(" ", 1)[1]
    command = (f"wait world; tick 375; anim 3; camera {start}; wait 2s; wait 64f; dump first; "
               "path route.path; film 7s pan 24fps; dump last; quit")
    manifest = json.loads(path.with_name("manifest.json").read_bytes())
    require(manifest["script"] == command and manifest["headless"] is True, "Wrong capture script")
    with path.with_name("kjk.log").open(encoding="utf-8", errors="replace") as log:
        require(any("KJK_SHADER_DIR: the shaders it holds are read from " in line for line in log),
                "Missing test shader directory")
    cfg = json.loads((folder / "settings.json").read_bytes())
    # KJK generates a fresh network host id in each empty home.
    cfg.pop("host.id", None)
    require(cfg["display.ssr"] == tier and cfg["display.msaa"] == "1"
            and cfg["display.frame_gen"] == "off", "Wrong reflection or antialiasing settings")
    keys = []
    for name in ("first", "last"):
        facts = json.loads(path.with_name(name + ".json").read_bytes())["facts"]
        pipes = facts["pipelines"]
        require(pipes["total"] > 0 and pipes["waiting"] == pipes["failed"] == 0, "Pipeline not ready")
        edges = facts["spire_edges"]
        land = route == "passage"
        require(edges["ssr_active"] is True and edges["ssr_requested"] is (enabled and not land)
                and edges["contact_requested"] is (enabled and land), "Wrong filter flags")
        water = facts["spire_water"]
        require(water["ssr"] == tier and (land or (water["frozen"] and water["enabled"] and water["sdf"])),
                "Wrong reflection tier or water state")
        sim = facts["sim"]
        require(sim["tick"] == 375 and sim["module"] == MODULES[route] and sim["hash"], "Unexpected scene")
        keys.append((sim["hash"], facts["render_adapter"], cfg, manifest["git"], manifest["mods"]))
    require(keys[0] == keys[1], "World changed during film")
    return camera, keys[0], np.memmap(path, dtype=np.uint8, mode="r", shape=(FRAMES, HEIGHT, WIDTH, 3))


def basis(direction):
    direction = direction / np.linalg.norm(direction)
    right = np.cross(direction, np.array([0., 1., 0.]))
    right /= np.linalg.norm(right)
    return np.array([right, np.cross(direction, right), direction])


def reproject(src, dst, x, y):
    """Project pixel centres between two rotations with a single camera centre."""
    k = (HEIGHT / 2) / np.tan(np.deg2rad(src[-1]) / 2)
    transform = (basis(dst[3:6]) @ basis(src[3:6]).T).astype(np.float32)
    dx = x - (WIDTH - 1) / 2
    dy = y - (HEIGHT - 1) / 2
    u, v, w = (row[0] * dx + row[1] * dy + np.float32(row[2] * k) for row in transform)
    u = (WIDTH - 1) / 2 + u * np.float32(k) / w
    v = (HEIGHT - 1) / 2 + v * np.float32(k) / w
    return u, v


def bilinear(frame, u, v):
    i = u.astype(np.int32)
    j = v.astype(np.int32)
    ax = u - i.astype(np.float32)
    ay = v - j.astype(np.float32)
    upper = frame[j, i] * (1 - ax) + frame[j, i + 1] * ax
    lower = frame[j + 1, i] * (1 - ax) + frame[j + 1, i + 1] * ax
    return upper * (1 - ay) + lower * ay


def luma(rgb):
    return np.einsum("...c,c->...", rgb, np.array([0.2126, 0.7152, 0.0722], dtype=np.float32))


def spikes(prev, now, following):
    # Isolated extrema only. An edge entering the frame is not itself a spike.
    return (abs(prev - following) <= 3) & (abs(prev - now) >= 12) & (abs(following - now) >= 12)


def measure(camera, films, rotate):
    # Fixed interior crop. Projecting between camera centres at different
    # positions would require depth. Do not treat parallax as flicker.
    y, x = np.mgrid[160:600, 80:1200].astype(np.float32)
    if rotate:
        require(np.all(camera[:, :3] == camera[0, :3]), "Camera translation needs depth")
    else:
        require(np.ptp(camera[:, :3], axis=0).max() > 1, "Expected a travelling camera")
    changed = []
    peaks = []
    ring = []
    for i in range(FRAMES):
        ring.append([luma(f[i]) for f in films])
        now = [a[160:600, 80:1200] for a in ring[-1]]
        changed.append([int(np.count_nonzero(abs(now[0] - b) >= 2)) for b in now[1:]])
        if i >= 2:
            if rotate:
                before, after = [reproject(camera[i - 1], camera[j], x, y) for j in (i - 2, i)]
                for u, v in (before, after):
                    require(u.min() >= 0 and u.max() < WIDTH - 1 and v.min() >= 0 and v.max() < HEIGHT - 1,
                            "Motion outside the comparison area")
                counts = []
                for j in range(len(films)):
                    flags = spikes(bilinear(ring[0][j], *before), ring[1][j][160:600, 80:1200],
                                   bilinear(ring[2][j], *after))
                    counts.append(int(np.count_nonzero(flags)))
                peaks.append(counts)
            ring.pop(0)
    result = {"frames": FRAMES, "pixels_per_frame": int(x.size),
              "changed_vs_off": np.sum(changed, axis=0).tolist(),
              "max_changed": np.max(changed, axis=0).tolist()}
    if rotate:
        result.update(isolated_peaks=np.sum(peaks, axis=0).tolist(), triplets=len(peaks))
    return result


def compare(route, tier, folders):
    require(len({p.resolve() for p in folders}) == len(folders), "Expected distinct runs")
    records = [clip(folder, route, tier, i % 2 == 1) for i, folder in enumerate(folders)]
    camera, key, _ = records[0]
    for pose, state, _ in records[1:]:
        require(np.array_equal(camera, pose) and key == state, "Unmatched cameras or run settings")
    return measure(camera, [film for _, _, film in records], route != "passage")


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    cli.add_argument("route", choices=MODULES)
    cli.add_argument("tier", choices=("full", "half"))
    cli.add_argument("off", type=Path)
    cli.add_argument("on", type=Path)
    cli.add_argument("repeat_off", type=Path)
    cli.add_argument("repeat_on", type=Path, nargs="?")
    args = cli.parse_args()
    roots = [args.off, args.on, args.repeat_off]
    if args.repeat_on:
        roots.append(args.repeat_on)
    print(json.dumps(compare(args.route, args.tier, roots)))
