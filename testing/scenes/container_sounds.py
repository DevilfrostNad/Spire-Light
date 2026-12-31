"""Create the optional K1 container sound fix. No game files are read."""
import argparse
import hashlib
from io import BytesIO
from pathlib import Path
import zipfile


SOURCE = Path(__file__).resolve().parents[2] / "installer" / "mods" / "containers"


def archive():
    output = BytesIO()
    with zipfile.ZipFile(output, "w") as store:
        for name in ("mod.toml", "records/containers.rec.toml"):
            body = (SOURCE / name).read_text(encoding="utf-8")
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
