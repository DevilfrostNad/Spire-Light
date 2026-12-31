"""Reproduce the two offline reflection diagnostics for a patched KJK source tree."""
import argparse
import hashlib
from pathlib import Path
import sys


SCENES = {
    "bay": ("7.5 -1.5 61.3 -125 -14 75", "7.5 -1.5 61.3 -125 -56 55", "7.5 -1.5 61.3 -125 -50 55"),
    "isle": ("56 147 25 135 -9 75", "46 162 25 190 -29 65", "46 162 25 160 -10 75"),
}
SSR = "d6f96b28db4fc7b77414db4e1da7b40012777eec62f1d93b1f9096ec768b6aa4"
MASK = "0ea495750ef1a77d0dd0845a3ddfd874c54e2c73b49b558a8e5853f842ba44f9"
INSIDE = "11b310150707403910e97454460f243b37a401801d665d50d356ee55bf029c55"
WATER = "d23c77d126b016c51a0d51fa6b0c0f038acbf1b08897e217625c9c1ecc67671f"


def commands(scene):
    script = "wait world; tick 375; anim 3; wait 36f; "
    for i, cam in enumerate(SCENES[scene]):
        script += (f"camera {cam}; wait 140f; dump a{i}; screenshot a{i}; "
                   f"wait 40f; dump b{i}; screenshot b{i}; ")
    return script + "quit"


# Green codes a hit outside the viewport with positive weight, red a
# negligible weight. Blue codes a projected hit in the viewport. Yellow
# means the fallback ran but did not find any wall geometry in range.
def marked(shader):
    old = "    if hit.kind == RAY_QUERY_INTERSECTION_NONE {"
    shader = shader.replace(old, old+"""
        if ssr.frame_debug.y != 0u {
            return RtReflection(true, vec4<f32>(1.0, 1.0, 0.0, 1.0));
        }""")
    old = "    let atten_base = select(0.35, 0.55, is_water_ssr);"
    shader = shader.replace(old, """    if ssr.frame_debug.y != 0u {
        let spire_clip = view.clip_from_world * vec4<f32>(origin + refl_dir * hit_t, 1.0);
        let spire_offscreen = spire_clip.w <= 0.0 || any(abs(spire_clip.xy) > vec2<f32>(spire_clip.w));
        let spire_tag = select(vec3<f32>(1.0,0.0,0.0), vec3<f32>(0.0,1.0,0.0), weight > 0.00001);
        return RtReflection(true, vec4<f32>(select(vec3<f32>(0.0,0.0,1.0), spire_tag, spire_offscreen),1.0));
    }
""" + old)
    old = "        return vec4<f32>(refl, 1.0);"
    shader = shader.replace(old, "        return vec4<f32>(0.0, 0.0, 0.0, 1.0);")
    return shader.encode()


# Keep the original fallback chain on a rejected hit, including surroundings.
def inside(shader):
    old = "    let atten_base = select(0.35, 0.55, is_water_ssr);"
    shader = shader.replace(old, """    let spire_clip = view.clip_from_world * vec4<f32>(origin + refl_dir * hit_t, 1.0);
    if spire_clip.w <= 0.0 || any(abs(spire_clip.xy) > vec2<f32>(spire_clip.w)) {
        return RtReflection(false, vec4<f32>(0.0));
    }
""" + old)
    return shader.encode()


def checked(data, expected):
    if hashlib.sha256(data).hexdigest() != expected:
        raise ValueError("Unexpected shader version. Use the Spire Light 1.3.0-dev.4 sources.")
    return data


def prepare(source, target):
    sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "water"))
    try:
        from water_check import frozen_water
    finally:
        sys.path.pop(0)
    folder = source / "crates/game_render/src"
    text = (folder / "ssr.wesl").read_text(encoding="utf-8")
    checked(text.encode(), SSR)
    water = checked(frozen_water(folder / "odyssey_water.wesl"), WATER)
    variants = {"native": None, "mask": checked(marked(text), MASK), "inside": checked(inside(text), INSIDE)}
    target.mkdir()
    for name, shader in variants.items():
        dest = target / name
        dest.mkdir()
        (dest / "odyssey_water.wesl").write_bytes(water)
        if shader:
            (dest / "ssr.wesl").write_bytes(shader)


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    options = cli.add_mutually_exclusive_group(required=True)
    options.add_argument("--prepare", nargs=2, type=Path, metavar=("PATCHED_SOURCE", "NEW_DIRECTORY"))
    options.add_argument("--commands", choices=SCENES)
    args = cli.parse_args()
    if args.prepare:
        prepare(*args.prepare)
    else:
        print(commands(args.commands))
