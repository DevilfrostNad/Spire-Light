"""Create the optional K1 container sound fix. No game files are read."""
import argparse
import hashlib
from io import BytesIO
from pathlib import Path
import zipfile


MANIFEST = """[mod]
id = "sl-container-sounds"
name = "Spire Light - Container sounds"
version = "0.1.0"
game = "k1"
engine_api = "0.4"
tier = 1
description = "Use existing K1 sounds for a plastic crate lock and a large locker closing."
authors = ["Spire Light"]

[capabilities]
records = true
"""
RECORDS = """[[records]]
record = "k1:2da/placeableobjsnds/plc_plstccrt"
[records.fields]
locked = "pl_plastic_lock"

[[records]]
record = "k1:2da/placeableobjsnds/plc_lockerlg"
[records.fields]
closed = "pl_lockrlg_close"
"""


def archive():
    output = BytesIO()
    with zipfile.ZipFile(output, "w") as store:
        for name, body in (("mod.toml", MANIFEST), ("records/containers.rec.toml", RECORDS)):
            info = zipfile.ZipInfo(name)
            info.create_system = 3
            info.external_attr = 0o100644 << 16
            store.writestr(info, body.encode("utf-8"))
    return output.getvalue()


def save(path):
    if path.suffix.lower() != ".zip":
        raise ValueError("Choose a new ZIP file outside the games and launcher.")
    data = archive()
    with path.open("xb") as file:
        file.write(data)
    return hashlib.sha256(data).hexdigest()


def main():
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    parser.add_argument("--out", type=Path, required=True, help="new ZIP file")
    args = parser.parse_args()
    try:
        digest = save(args.out)
    except (OSError, ValueError) as exc:
        parser.error(str(exc))
    print(digest, args.out.name, sep="  ")


if __name__ == "__main__":
    main()
