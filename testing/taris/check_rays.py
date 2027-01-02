"""Check six directly triggered effects on Taris in both K1 combat modes."""
import argparse
import json
from pathlib import Path
import tomllib

from check_textures import changes, frame, profile_order, require, validate_scene

# visualeffects.2da row, duration model, active spray texture. Ion 02
# is a negative control: the pack does not supply the lens ring.
EFFECTS = (
    (2049, "v_ionray01_dur", "fx_beam03"),
    (2050, "v_ionray02_dur", "fx_lensring"),
    (2051, "v_coldray_dur", "fx_beam02"),
    (2052, "v_stunray_dur", "fx_beam03"),
    (2037, "v_lightns_dur", "fx_lightning"),
    (2066, "v_fshock_dur", "fx_lightning"),
)
NAMES = ("base", "beam", "off")
REGION = (0, 120, 960, 500)


def commands():
    cmd = ("wait world; camera 101.1 89.8 1.41 180 -4 47; tick 80; wait 4s; "
           "wait 95f; dump s0; screenshot face0; ")
    for i, (row, _, _) in enumerate(EFFECTS):
        t = 80 + 160 * i
        cmd += (f"vfx {row} sithpatrol022 0.9 player; "
                f"tick {t+45}; wait 8f; dump d{row}; screenshot face{i+1}; "
                f"tick {t+85}; wait 8f; dump h{row}; screenshot hit{i+1}; "
                f"tick {t+160}; wait 8f; dump z{row}; ")
    return cmd + "screenshot repeat; quit"


def check_effect(f, mode, tick, effect):
    validate_scene(f, mode, tick)
    require(f["characters"]["roster"][7]["who"] == "sithpatrol022", "Wrong target.")
    live = [(v["model"], s[1][0]) for v in f["script_fx"]["live"] for s in v["sprays"] if s[-1] > 0]
    active = {pair for pair in live if any(pair[0] == m for _, m, _ in EFFECTS)}
    expected = {effect[1:]} if effect else set()
    observed = {(model, tex) for _, model, tex in EFFECTS if (model, tex) in active}
    require(observed == expected and all(effect and m == effect[1] for m, _ in active),
            f"Missing or lingering effect at {tick}.")
    if effect and effect[0] == 2050:
        require(not any(tex in {"fx_beam01", "fx_beam02", "fx_beam03", "fx_lightning", "fx_drain"}
                        for _, tex in live), "Replaced texture in control.")
    return f["sim"]["hash"], f["camera_frame"]


def read_run(folder, profiles, name, mode):
    path = (profiles / (name + ".toml")).absolute()
    meta = json.loads((folder / "manifest.json").read_bytes())
    require(meta["headless"] is True and meta["script"] == commands() and
            Path(meta["mods"]["file"]) == path and meta["git"] and meta["render_adapter"],
            "Check script, renderer, revision and profile.")
    profile_order(tomllib.loads(path.read_text(encoding="utf-8-sig")), name)

    def state(label, tick, effect=None):
        f = json.loads((folder / (label + ".json")).read_bytes())["facts"]
        return check_effect(f, mode, tick, effect)

    states = [state("s0", 80)]
    for i, effect in enumerate(EFFECTS):
        start = 80 + i * 160
        for key, offset in (("d", 45), ("h", 85), ("z", 160)):
            states.append(state(key + str(effect[0]), start + offset, None if key == "z" else effect))
    return meta["git"], meta["render_adapter"], states


def colors(im):
    from PIL import ImageChops
    r, g, b = im.split()
    white = ImageChops.darker(r, ImageChops.darker(g, b))
    surplus = ImageChops.subtract(g, ImageChops.lighter(r, b))
    green = ImageChops.darker(g.point(lambda x: 255 if x >= 140 else 0), surplus)
    return sum(white.histogram()[245:]), sum(green.histogram()[50:])


def compare(profiles, folders, mode):
    require(len(folders) == 3 and len({p.resolve() for p in folders}) == 3, "Need base, beam, off.")
    runs = [read_run(p, profiles, n, mode) for p, n in zip(folders, NAMES)]
    require(runs[0] == runs[1] == runs[2], "Mismatched simulation, camera, adapter or revision.")
    report = {}
    shots = ["face0"] + [f"{key}{i+1}" for i in range(len(EFFECTS)) for key in ("face", "hit")] + ["repeat"]
    for shot in shots:
        images = [frame(p / (shot + ".png")).crop(REGION) for p in folders]
        white, green = zip(*(colors(im) for im in images))
        report[shot] = dict(white=white, green=green, changed=[changes(images[0], im) for im in images[1:]])
    return report


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    cli.add_argument("mode", choices=("classic", "ja"))
    cli.add_argument("paths", nargs="*", type=Path)
    args = cli.parse_args()
    if not args.paths:
        print(commands())
    elif len(args.paths) == 4:
        print(json.dumps(compare(args.paths[0], args.paths[1:], args.mode), indent=2))
    else:
        cli.error("Supply profiles, base, beam and off in order.")
