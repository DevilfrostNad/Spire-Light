"""Check six directly triggered effects on Taris in both K1 combat modes."""
import argparse
import json
import math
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


MENU = (
    "wait world; tick 100; wait 4s; wait 64f; dump start; screenshot face0; "
    "ui cursor 867 444; tick 136; wait 10f; dump hover; ui mouse tap left; tick 156; wait 10f; "
    "dump queue; screenshot face1; camera 101.1 89.8 1.41 180 -4 47; "
    "tick 220; wait 8f; dump hit; screenshot face2; tick 255; wait 8f; dump hold; screenshot face3; "
    "tick 295; wait 8f; dump late; screenshot repeat; quit"
)
MENU_POWERS = {"lightning": ("ip_lightning", "v_lightnx_dur", "fx_lightning"),
               "drain": ("ip_drainlife", "v_drain_dur", "fx_drain")}
MENU_TICKS = {"start": 100, "hover": 136, "queue": 156, "hit": 220, "hold": 255, "late": 295}


def menu_sample(f, key, power):
    validate_scene(f, "classic", MENU_TICKS[key])
    slot, model, texture = MENU_POWERS[power]
    target = f["characters"]["roster"][7]
    require(target["who"] == "sithpatrol022", "Wrong target.")
    battle = f["rtwp"]
    require(not battle["paused"], "Disable autopause on enemy sighting.")
    if key == "hover":
        require(battle["ui"]["hovered_hud_tag"] == "BTN_TARGET1", "Missed the power button.")
    if key in ("queue", "hit", "hold"):
        require(battle["round"]["active_slot"] == slot, "Power not queued.")
    if key in ("hit", "hold"):
        require(any(s[1][0] == texture and s[-1] > 0 for v in f["script_fx"]["live"]
                    if v["model"] == model for s in v["sprays"]), "No active beam.")
    return f["sim"]["hash"], f["camera_frame"], battle["me"]["fp"], target["hp"]


def menu_run(folder, power):
    states = [menu_sample(json.loads((folder / (key + ".json")).read_bytes())["facts"], key, power)
              for key in MENU_TICKS]
    require(states[0][2] - states[3][2] == 20, "Unexpected Force cost.")
    return states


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
    script = MENU if mode in MENU_POWERS else commands()
    require(meta["headless"] is True and meta["script"] == script and
            Path(meta["mods"]["file"]) == path and meta["git"] and meta["render_adapter"],
            "Check script, renderer, revision and profile.")
    profile_order(tomllib.loads(path.read_text(encoding="utf-8-sig")), name)

    if mode in MENU_POWERS:
        return meta["git"], meta["render_adapter"], menu_run(folder, mode)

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


def same_camera(a, b):
    # KJK stores camera_at as f32. Allow one f32 spacing at the larger
    # coordinate. The view, zoom and remaining metadata must agree.
    def position(c):
        return c.get("camera_at", [])
    if a == b:
        return True
    if a.keys() != b.keys() or any(a[k] != b[k] for k in a if k != "camera_at"):
        return False
    if len(position(a)) != 3 or len(position(b)) != 3:
        return False
    return all(math.isfinite(x) and math.isfinite(y) and
               abs(x - y) <= math.ldexp(1.0, max(-149, math.frexp(max(abs(x), abs(y)))[1] - 24))
               for x, y in zip(position(a), position(b)))


def compare(profiles, folders, mode):
    require(len(folders) == 3 and len({p.resolve() for p in folders}) == 3, "Need base, beam, off.")
    runs = [read_run(p, profiles, n, mode) for p, n in zip(folders, NAMES)]
    report = {}
    if mode in MENU_POWERS:
        # A mouse click can arrive on a different simulation step even with
        # identical dump ticks. Never classify these as deterministic pairs.
        require(all(r[:2] == runs[0][:2] for r in runs), "Mismatched adapter or revision.")
        states = [r[2] for r in runs]
        require(all(same_camera(s[1], ref[1]) for row in states for s, ref in zip(row[3:], states[0][3:])),
                "Mismatched combat camera.")
        report["menu"] = dict(same_hashes=all([s[0] for s in row] == [s[0] for s in states[0]] for row in states),
                              target_hp=[[s[3] for s in row] for row in states])
        shots = ["face0", "face1", "face2", "face3", "repeat"]
    else:
        require(runs[0] == runs[1] == runs[2], "Mismatched simulation, camera, adapter or revision.")
        shots = ["face0"] + [f"{key}{i+1}" for i in range(len(EFFECTS)) for key in ("face", "hit")] + ["repeat"]
    for shot in shots:
        images = [frame(p / (shot + ".png")).crop(REGION) for p in folders]
        white, green = zip(*(colors(im) for im in images))
        report[shot] = dict(white=white, green=green, changed=[changes(images[0], im) for im in images[1:]])
    return report


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    cli.add_argument("mode", choices=("classic", "ja", *MENU_POWERS))
    cli.add_argument("paths", nargs="*", type=Path)
    args = cli.parse_args()
    if not args.paths:
        print(MENU if args.mode in MENU_POWERS else commands())
    elif len(args.paths) == 4:
        print(json.dumps(compare(args.paths[0], args.paths[1:], args.mode), indent=2))
    else:
        cli.error("Supply profiles, base, beam and off in order.")
