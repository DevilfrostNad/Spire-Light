"""Measure shadow detail on the Upper City patrol. Game captures stay on this PC."""
import argparse
import json
from pathlib import Path
import re
from struct import iter_unpack
from statistics import median, quantiles


SCRIPT = (
    "wait world; tick 375; anim 3; wait 36f; "
    "camera 188 101 1.65 180 -4 57; wait 90f; dump west; screenshot west; "
    "camera 181 93 1.72 90 -4 55; wait 90f; dump north; screenshot north; "
    "camera 181.15 99.3 1.45 270 -7 42; wait 90f; dump front; screenshot front; "
    "camera 181.6 97.7 1.55 87 -6 51; wait 90f; dump armor; screenshot armor; quit"
)
# Regions include background. All coordinates refer to the 1280x720 frame.
AREAS = {
    "armor": {"back": (343, 297, 409, 382), "helmet": (357, 227, 390, 283),
              "wall": (114, 180, 232, 284), "door": (702, 240, 878, 319),
              "strip": (160, 350, 291, 364)},
    "front": {"chest": (547, 242, 702, 310), "passerby": (180, 221, 203, 251)},
    "west": {"sky": (357, 48, 551, 132), "droid": (273, 338, 296, 367)},
    "north": {"droid": (633, 365, 679, 450)},
}
SHADER = "odyssey_ambient.wesl"
MARKER = "INFO kjk_game::shader_checks: KJK_SHADER_DIR: the shaders it holds are read from "


def require(ok, message):
    if not ok:
        raise ValueError(message)


def source(enabled):
    data = (Path(__file__).resolve().parents[2] / "installer" / "shading" / SHADER).read_bytes()
    key = b"const SPIRE_METAL_FILL: bool = false;"
    require(data.count(key) == 1 and b"const SPIRE_ROOM_GUARD: bool = true;" in data,
            "Check the ambient shader switches.")
    return data.replace(key, key.replace(b"false", b"true")) if enabled else data


def prepare(root):
    # A new directory only. Never write into a player's shader folder.
    root.mkdir()
    for name in ("off", "on"):
        folder = root / name
        folder.mkdir()
        (folder / SHADER).write_bytes(source(name == "on"))


def settings(cfg):
    display = {k[8:]: v for k, v in cfg.items() if k.startswith("display.")}
    expected = dict(lighting="enhanced", pbr="true", ssr="full", effects="high", msaa="taa",
                    frame_gen="off", tonemap="agx", exposure_bias="0.0", gamma="0.50")
    require(all(display.get(k) == v for k, v in expected.items()), "Check display settings.")
    require(display["size"] in ("1280x720", "1920x1080") and display["dark_room_light"] in ("0.35", "0.70"),
            "Use 720p or 1080p and a supported fill level.")
    return display


def validate(facts, size):
    sim, p = facts["sim"], facts["pipelines"]
    require(sim["tick"] == 375 and sim["module"] == "tar_m02ac" and not sim["script_faults"]
            and not sim["cap_hits"] and re.fullmatch("[a-f0-9]{64}", sim["hash"]), "Wrong patrol state.")
    require(p["failed"] == p["waiting"] == 0 and p["total"] > 0, "Shader pipelines not ready.")
    require(facts["ui"]["window"] == size and facts["frame_gen"]["generated_frames"] == 0,
            "Unexpected frame size or frame generation.")
    modes = {("advanced", "kjk.kotor.classic_rtwp"): "classic", ("ja", None): "ja"}
    mode = modes.get((facts["duel"]["rules"], facts["rtwp"]["mode"]))
    require(mode, "Unknown combat rules.")
    return mode, sim["hash"]


def luma(pixels):
    # Encoded sample levels, not the physical brightness of the display.
    values = [0.2126*r + 0.7152*g + 0.0722*b for r, g, b in pixels]
    cuts = quantiles(values, n=10, method="inclusive")
    return [round(median(values), 2), round(cuts[-1] - cuts[0], 2)]


def read(folder, shader, enabled):
    from PIL import Image
    display = settings(json.loads((folder / "settings.json").read_bytes()))
    size = list(map(int, display["size"].split("x")))
    run, = (folder / "home" / "logs").iterdir()
    doc = json.loads((run / "manifest.json").read_bytes())
    require(doc["headless"] and doc["script"] == SCRIPT and doc["render_adapter"], "Wrong camera script or adapter.")
    files = list(shader.iterdir())
    require(files == [shader / SHADER] and files[0].read_bytes() == source(enabled), "Wrong ambient shader.")
    log = (run / "kjk.log").read_text(encoding="utf-8", errors="replace")
    dirs = [line.partition(MARKER)[2] for line in log.splitlines() if MARKER in line]
    require(dirs == [str(shader.resolve())] and " ERROR " not in log and "failed to process shader" not in log.lower(),
            "KJK did not confirm the requested shader folder or logged errors.")
    rows, states = {}, set()
    for name, regions in AREAS.items():
        facts = json.loads((run / (name + ".json")).read_bytes())["facts"]
        states.add(validate(facts, size))
        with Image.open(run / (name + ".png")) as image:
            require(image.format == "PNG" and list(image.size) == size, "Wrong capture size.")
            for key, rect in regions.items():
                bounds = tuple(v * size[1] // 720 for v in rect)
                patch = image.crop(bounds).convert("RGB")
                rows[name + "/" + key] = luma(iter_unpack("BBB", patch.tobytes()))
    require(len(states) == 1, "The patrol moved during the capture.")
    return (states.pop(), display, doc["git"], doc["render_adapter"], doc["mods"]), rows


def compare(off, on, shader_off, shader_on):
    before, a = read(off, shader_off, False)
    after, b = read(on, shader_on, True)
    require(before == after, "Different state, mode, display, engine metadata, adapter or profile.")
    return {"mode": before[0][0], "size": before[1]["size"], "fill": before[1]["dark_room_light"],
            "columns": ["median", "p90-p10"], "off": a, "on": b}


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    group = cli.add_mutually_exclusive_group()
    group.add_argument("--prepare", type=Path)
    group.add_argument("--compare", type=Path, nargs=4, metavar=("OFF", "ON", "SHADER_OFF", "SHADER_ON"))
    args = cli.parse_args()
    if args.compare:
        print(json.dumps(compare(*args.compare), indent=2))
    else:
        if args.prepare:
            prepare(args.prepare)
        print(SCRIPT)
