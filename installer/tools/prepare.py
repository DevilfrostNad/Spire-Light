"""Verify and stage the four offline Spire Light ZIPs consumed by go:embed."""
from __future__ import annotations

import argparse
import importlib.util
import json
from pathlib import Path
import re
import shutil
import stat
import sys
import tempfile
import zipfile

INSTALLER = Path(__file__).resolve().parents[1]
ROOT = INSTALLER.parent
# Load exactly the sibling packaging rules, regardless of the working directory.
spec = importlib.util.spec_from_file_location("spire_engine", INSTALLER / "engine" / "build.py")
engine = importlib.util.module_from_spec(spec)
spec.loader.exec_module(engine)

STANDARD_SHA = "f1b2fedb1bc3c916c766a7bbaa4231d81cb006fdcf1738dff6376988aae7fc40"
PACKS = {
    "full.zip": ("dist/0.2.0/Spire-Light-Full-0.2.0.zip",
                 "125c74ee248af226eac5edd23f2f91d8ba0432250d0215559d680cfac9dad234"),
    "lite.zip": ("dist/0.2.0/Spire-Light-Lite-0.2.0.zip",
                 "a878b9841ed778dc459df12423da8ae8e472a17478725533a57c6cdc57d250c8"),
    "haze.zip": ("dist/0.4.0/Spire-Light-Dantooine-Haze-0.4.0.zip",
                 "18d2d62d505be8d95a3ef98aa15856d6294b7aa003938169f3daa8373cad72aa"),
}


def verify_player(path: Path, standard: bool):
    """Check a staged copy. No archive member name is used as a destination."""
    with zipfile.ZipFile(path) as archive:
        if standard:
            # Already matched the exact published Windows x64 release by SHA-256.
            if f"kjk-v{engine.ENGINE}-windows-x86_64/kjk.exe" not in archive.namelist():
                raise ValueError("Missing standard KJK player")
            return
        names = archive.namelist()
        if len(names) != len(engine.FILES) or set(names) != set(engine.FILES):
            raise ValueError("Expected the five Spire Light engine files, each once")
        for item in archive.infolist():
            limit = {"kjk.exe": 500 << 20, "SPIRE-ENGINE.json": 16384}.get(item.filename, 32 << 20)
            if (item.filename != item.orig_filename or not 0 < item.file_size <= limit or item.flag_bits & 1
                    or stat.S_IFMT(item.external_attr >> 16) not in (0, stat.S_IFREG)
                    or item.compress_type not in (zipfile.ZIP_DEFLATED, zipfile.ZIP_STORED)):
                raise ValueError("Invalid engine member " + item.filename)
        with tempfile.TemporaryDirectory(dir=path.parent, prefix=".verify-") as tmp:
            executable = Path(tmp) / "check-player.bin"
            with archive.open("kjk.exe") as src, executable.open("xb") as dst:
                shutil.copyfileobj(src, dst, length=1 << 20)
            engine.check_exe(executable)
            checksum = engine.sha(executable)
        expected = dict(engine=engine.ENGINE, spire="1.2.0", commit=engine.COMMIT,
                        patch_sha256=engine.PATCH_SHA, portraits_sha256=engine.PORTRAIT_SHA,
                        detail_sha256=engine.DETAIL_SHA, sha256=checksum)
        # Require the exact patch set of each supported engine.
        # Keep the independent QA players out of installer packages.
        dev = dict(expected, spire=engine.SPIRE, edges_sha256=engine.EDGES_SHA)
        prior = dict(dev, spire=engine.PREVIOUS_COMBINED, photo_sha256=engine.PHOTO_SHA, speech_sha256=engine.SPEECH_SHA)
        controls = dict(prior, spire=engine.CONTROLS_VERSION, controls_sha256=engine.CONTROLS_SHA)
        guard = dict(controls, spire=engine.GUARD_VERSION, guard_sha256=engine.GUARD_SHA)
        progress = dict(guard, spire=engine.PROGRESS_VERSION, progress_sha256=engine.PROGRESS_SHA)
        voice = dict(progress, spire=engine.VOICE_CACHE_VERSION, voice_cache_sha256=engine.VOICE_CACHE_SHA)
        equipment = dict(voice, spire=engine.EQUIPMENT_VERSION, equipment_sha256=engine.EQUIPMENT_SHA)
        labels = dict(equipment, spire=engine.LABELS_VERSION, labels_sha256=engine.LABELS_SHA)
        container = dict(labels, spire=engine.CONTAINER_VERSION, container_sha256=engine.CONTAINER_SHA)
        swap = dict(container, spire=engine.SWAP_VERSION, swap_sha256=engine.SWAP_SHA)
        pair = dict(swap, spire=engine.PAIR_VERSION, pair_sha256=engine.PAIR_SHA)
        tap = dict(pair, spire=engine.TAP_VERSION, tap_sha256=engine.TAP_SHA)
        arrows = dict(tap, spire=engine.ARROWS_VERSION, arrows_sha256=engine.ARROWS_SHA)
        heads = dict(arrows, spire=engine.STOCK_HEADS_VERSION, stock_heads_sha256=engine.STOCK_HEADS_SHA)
        people = dict(heads, spire=engine.STOCK_PEOPLE_VERSION, stock_people_sha256=engine.STOCK_PEOPLE_SHA)
        combined = dict(people, spire=engine.COMBINED, stock_gear_sha256=engine.STOCK_GEAR_SHA)
        catalog = dict(combined, spire=engine.CLIP_VERSION, clip_catalog_sha256=engine.CLIP_SHA)
        accepted = (expected, dev, prior, controls, guard, progress, voice, equipment, labels, container,
                    swap, pair, tap, arrows, heads, people, combined, catalog)
        if json.loads(archive.read("SPIRE-ENGINE.json")) not in accepted:
            raise ValueError("Engine metadata, patch or executable checksum mismatch")
        # Reading all the notices also checks their CRCs.
        for name in set(names) - {"kjk.exe", "SPIRE-ENGINE.json"}:
            archive.read(name)


def prepare(player: Path, sha256: str, *, standard: bool, assets: Path):
    if not re.fullmatch(r"[a-fA-F0-9]{64}", sha256) or (standard and sha256.lower() != STANDARD_SHA):
        raise ValueError("Expected a valid engine archive SHA-256")
    inputs = {"engine.zip": (player, sha256.lower())}
    inputs.update({name: (ROOT / src, sha) for name, (src, sha) in PACKS.items()})
    if assets.is_symlink() or (assets.exists() and getattr(assets.lstat(), "st_file_attributes", 0) & 0x400):
        raise ValueError("The assets directory cannot be a link")
    with tempfile.TemporaryDirectory(dir=assets.parent, prefix=".spire-embed-") as tmp:
        stage = Path(tmp)
        hashes = {}
        for name, (source, expected) in inputs.items():
            if source.is_symlink() or not source.is_file():
                raise ValueError(f"Missing regular file for {name}")
            staged = stage / name
            shutil.copyfile(source, staged)
            hashes[name] = engine.sha(staged)
            if hashes[name] != expected:
                raise ValueError(f"SHA-256 mismatch for {name}")
        verify_player(stage / "engine.zip", standard)
        data = (json.dumps(hashes, sort_keys=True, indent=2) + "\n").encode()
        (stage / "hashes.json").write_bytes(data)
        # Keep unrelated files, e.g. info.txt. Publish the hash list last.
        assets.mkdir(exist_ok=True)
        for name in (*hashes, "hashes.json"):
            (stage / name).replace(assets / name)
        return hashes


def main(argv=None):
    cli = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    variant = cli.add_mutually_exclusive_group(required=True)
    variant.add_argument("--engine", type=Path, help="Patched KJK ZIP produced by engine/build.py")
    variant.add_argument("--standard", type=Path, help="Official, unpatched KJK v0.26.1 Windows x64 ZIP")
    cli.add_argument("--sha256", help="Required SHA-256 of --engine")
    args = cli.parse_args(argv)
    if (args.engine is None) != (args.sha256 is None):
        cli.error("--engine and --sha256 must be supplied together, or use --standard alone")
    hashes = prepare(args.standard or args.engine, STANDARD_SHA if args.standard else args.sha256,
                     standard=bool(args.standard), assets=INSTALLER / "assets")
    print(json.dumps(hashes, indent=2, sort_keys=True))


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, zipfile.BadZipFile, EOFError) as error:
        sys.exit(f"Asset preparation stopped. {error}")
