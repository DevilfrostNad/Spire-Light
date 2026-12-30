"""Small off-screen scattering probe. Run via check_selection.py --scatter."""
import math
import struct
import wgpu
from wgpu.utils.compute import compute_with_buffers

WIDTH, HEIGHT = 640, 360
SAMPLES = WIDTH * HEIGHT


def kernel(shader, optimized):
    # Keep KJK's loop, phase, noise and coefficients. Replace the camera,
    # depth texture and sun march with a fixed pinhole view and two planes.
    def part(start, end):
        a = shader.index(start)
        return shader[a:shader.index(end, a)]

    loop = part("        // 2. Local light cones", "\n    }\n\n    scatter = sanitize_hdr")
    a = loop.index("@if(SS_OPT) {")
    b = loop.index("\n}\n", a)
    loop = loop[:a] + (loop[a+len("@if(SS_OPT) {"):b] if optimized else "") + loop[b+2:]
    return "\n".join((
        part("const VOL_LIGHTS:", "@if(VOL_MARCH)"),
        part("fn sanitize_hdr(", "fn view_distance("),
        part("fn ign_noise(", "fn world_from_screen("),
        part("fn hg_phase(", "@if(VOL_RT_OCCLUSION)"),
        """
@group(0) @binding(0) var<storage, read> vol: VolumetricUniform;
@group(0) @binding(1) var<storage, read_write> image: array<f32>;
@compute @workgroup_size(64)
fn main(@builtin(global_invocation_id) id: vec3<u32>) {
    let px = vec2<f32>(f32(id.x % 640u), f32((id.x / 640u) % 360u)) + 0.5;
    let ray_dir = normalize(vec3<f32>((px.x-320.0)/320.0, (180.0-px.y)/320.0, -1.0));
    let scene_dist = select(24.0, 0.5, id.x >= 230400u);
    let jitter = ign_noise(px, f32(vol.counts.x & 63u));
    var scatter = vec3<f32>(0.0);
""", loop,
        """
    scatter = sanitize_hdr(min(scatter * vol.settings.x, vec3<f32>(0.15)));
    image[id.x] = scatter.r;
}
"""))


def check(source, project):
    code = source.read_text(encoding="utf-8")
    print("Adapter", wgpu.utils.get_default_device().adapter.info["device"])
    for limit in (10, 16):
        frames = []
        for enabled in (0, 1):
            versions = []
            for name in ("raw", "cull"):
                data = (project / f"{limit}-{enabled}-{name}.bin").read_bytes()
                if len(data) != 1648:
                    raise ValueError("Unexpected volumetrics block size")
                result = compute_with_buffers({0: data}, {1: (2*SAMPLES, "f")},
                                              kernel(code, name == "cull"), n=2*SAMPLES//64)[1]
                if any(result[SAMPLES:]):
                    raise ValueError("Scattering in front of the 0.5 m cutoff")
                values = list(result[:SAMPLES])
                if not all(math.isfinite(v) and 0 <= v < 0.151 for v in values) or not any(values):
                    raise ValueError("Invalid local scattering")
                versions.append(values)
            error = max(abs(a - b) for a, b in zip(*versions))
            if error > 1e-6:
                raise ValueError(f"Optimized and ordinary runs diverged by {error}")
            frames.append(versions[1])
            (project / f"{limit}-{enabled}.f32").write_bytes(
                struct.pack(f"<{SAMPLES}f", *versions[1]))
            print(f"limit={limit} enabled={enabled} max_abs_difference={error:.3g}")
        added = sum(a == 0.0 and b > 1e-8 for a, b in zip(*frames))
        if not added:
            raise ValueError("The fixed example failed to restore any visible scattering")
        print(f"limit={limit}: restored scattering at {added} of {SAMPLES} samples")
