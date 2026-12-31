"""Build a local K1 lighting experiment for the Undercity passage.

No game input. Only one constant RGB swatch and a Tier 1 manifest.
"""
import argparse
import hashlib
from io import BytesIO
from pathlib import Path
import struct
import zipfile


RESOURCE = "m04aa_04a_a0002i"
COLOURS = {"dim": (16, 16, 20), "mid": (32, 32, 40)}
MANIFEST = """[mod]
id = "sl-taris-passage"
name = "Spire Light - Undercity passage ({level})"
version = "0.1.0"
game = "k1"
engine_api = "0.4"
tier = 1
description = "Local trial of a constant light level in one Undercity passage."
authors = ["Spire Light"]

[capabilities]
assets = true
"""


def archive(level):
    red, green, blue = COLOURS[level]
    # Uncompressed BGR24, 4x4. No pixels or UV data from the installed game.
    tga = struct.pack("<BBB9xHHBB", 0, 0, 2, 4, 4, 24, 0) + bytes((blue, green, red)) * 16
    output = BytesIO()
    with zipfile.ZipFile(output, "w") as store:
        for name, body in (("mod.toml", MANIFEST.format(level=level).encode("utf-8")),
                           (f"Override/{RESOURCE}.tga", tga)):
            info = zipfile.ZipInfo(name)
            info.create_system = 3
            info.external_attr = 0o100644 << 16
            store.writestr(info, body)
    return output.getvalue()


def save(out, level):
    if out.suffix.lower() != ".zip":
        raise ValueError("Choose a new ZIP file outside your games and launcher.")
    data = archive(level)
    with out.open("xb") as file:
        file.write(data)
    return hashlib.sha256(data).hexdigest()


def main():
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    parser.add_argument("--out", type=Path, required=True, help="new ZIP file")
    parser.add_argument("--level", required=True, choices=COLOURS)
    args = parser.parse_args()
    try:
        digest = save(args.out, args.level)
    except (OSError, ValueError) as exc:
        parser.error(str(exc))
    print(digest, args.out.name, sep="  ")


if __name__ == "__main__":
    main()
