"""Build and smoke-test the redistributable KJK Windows player for Spire Light."""
from __future__ import annotations

import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import struct
import subprocess
import sys
import tempfile
import zipfile

ROOT = Path(__file__).resolve().parents[2]
MODELS = ROOT / "experimental" / "models"
PORTRAITS = ROOT / "experimental" / "portraits" / "Spire-Light-Portraits-K1.patch"
PORTRAIT_SHA = "59fc4353d5faa74137c5421063472c431af7e6beced098198beb84d173f42217"
DETAIL = ROOT / "experimental" / "detail" / "Spire-Light-Detail-K1.patch"
DETAIL_SHA = "bb337c39b9e028d2a4ccbc9751289d6fc88fb0a8c47fcc372e235029bf1dcfeb"
EDGES = ROOT / "experimental" / "edges" / "Spire-Light-Edges-K1.patch"
EDGES_SHA = "82e54030ba7935d5fdbb16c996642c01ee9bd8a457855ae24d03359c3965c838"
# The field-test recipes build on dev.1 and add their own version suffix.
SPIRE = "1.3.0-dev.1"
PREVIOUS_COMBINED = "1.3.0-dev.2"
CONTROLS_VERSION = "1.3.0-dev.3"
GUARD_VERSION = "1.3.0-dev.4"
PROGRESS_VERSION = "1.3.0-dev.5"
VOICE_CACHE_VERSION = "1.3.0-dev.6"
EQUIPMENT_VERSION = "1.3.0-dev.7"
LABELS_VERSION = "1.3.0-dev.8"
CONTAINER_VERSION = "1.3.0-dev.9"
SWAP_VERSION = "1.3.0-dev.10"
PAIR_VERSION = "1.3.0-dev.11"
TAP_VERSION = "1.3.0-dev.12"
ARROWS_VERSION = "1.3.0-dev.13"
STOCK_HEADS_VERSION = "1.3.0-dev.14"
STOCK_PEOPLE_VERSION = "1.3.0-dev.15"
COMBINED = "1.3.0-dev.16"
CLIP_VERSION = "1.3.0-dev.17"
CLIP_CATALOG = ROOT / "experimental" / "motion" / "Spire-Light-Clip-Catalog-K1.patch"
CLIP_SHA = "dc53eb348ae438cf2e74e6d09ceae65a6df3f479e75a42115de597d7170e3c28"
GRIP_VERSION = "1.3.0-dev.19"
GRIP = CLIP_CATALOG.with_name("Spire-Light-Grip-K1.patch")
GRIP_SHA = "df6f5fd41de8c12955486f106d523f10e720dc26727fc1090caf55574ca594a2"
TRANSITIONS_VERSION = "1.3.0-dev.18"
TRANSITIONS = CLIP_CATALOG.with_name("Spire-Light-Transitions-K1.patch")
TRANSITIONS_SHA = "9549045d6d8032573bfee5c666386227f77d4a8d0ebe9450fe50be21a8f09d84"
STOCK_GEAR = DETAIL.with_name("Spire-Light-Stock-Gear-K1.patch")
STOCK_GEAR_SHA = "8c5c73a67264fb74c2da207e1839fa6e832b2778ade553e0fbffc3cfbb1edba6"
STOCK_PEOPLE = DETAIL.with_name("Spire-Light-Stock-People-K1.patch")
STOCK_PEOPLE_SHA = "f6d076b3260495fdd2ec9b82835a7ea94a3135785b7e5442991ae53b1840d41f"
STOCK_HEADS = DETAIL.with_name("Spire-Light-Stock-Heads-K1.patch")
STOCK_HEADS_SHA = "eb14dd0278fe6ed15b4d2b64ecf4d8142513a4fe066019ab2aefdd3380b9ef7d"
ARROWS = ROOT / "experimental" / "equipment" / "Spire-Light-Arrows-K1.patch"
ARROWS_SHA = "24c6fca313865da8dd8dc57e6265d2c0733c4d1432539e74671ea2dad63ca3ed"
TAP = ROOT / "experimental" / "equipment" / "Spire-Light-Tap-K1.patch"
TAP_SHA = "8bec8e0c850ab9753746cd7c2b2a140b0fdd45c612eafea7e06b44d874766d48"
PAIR = ROOT / "experimental" / "equipment" / "Spire-Light-Pair-K1.patch"
PAIR_SHA = "a8f218ac665a2bf17f34fc8c17ede592f28ee85468d20cadc52bc9ec43affe7a"
SWAP = ROOT / "experimental" / "equipment" / "Spire-Light-Swap-K1.patch"
SWAP_SHA = "7ccd14655b2f7212c3fb35446d5dc7e592a962e690f1cc4a3e35cf7b3adc4213"
CONTAINER = ROOT / "experimental" / "equipment" / "Spire-Light-Container-K1.patch"
CONTAINER_SHA = "ad1dcbb1f0c666c89afe11304348eef1a11533722bf3cccd7d89ab5e2e777f6d"
LABELS = ROOT / "experimental" / "equipment" / "Spire-Light-Labels-K1.patch"
LABELS_SHA = "94937d1ba3b3a00d07d40186311bb962983d48e7fbec0ebfd9573bf1ac87859d"
EQUIPMENT = ROOT / "experimental" / "equipment" / "Spire-Light-Equipment-K1.patch"
EQUIPMENT_SHA = "9652ab8f5efe2cfcd0d1decf88264209c9a2296a8172cb200994c4bbcffbd560"
VOICE_CACHE = ROOT / "experimental" / "setup" / "Spire-Light-VoiceCache-K1.patch"
VOICE_CACHE_SHA = "842305ee56507fd8738c228a5a7621e95e63202692d2c91472e2c20f76783fe9"
PROGRESS = ROOT / "experimental" / "setup" / "Spire-Light-Import-K1.patch"
PROGRESS_SHA = "712b684ec7255b63c657aba8983b5cf0c31d5683d2fd9ba4c73b07e386257016"
GUARD = ROOT / "experimental" / "transparency" / "Spire-Light-Guard-K1.patch"
GUARD_SHA = "5cd9c8edeff8bea04328e98091d326dc0ddd90be2a566959a7826458a8dbe637"
PHOTO = ROOT / "experimental" / "photo" / "Spire-Light-Photo-K1.patch"
PHOTO_SHA = "ef894ad0ee0dec38ee1cb4c42a12104a1845d7e5c5f7d2da13a9ebe674077d23"
CONTROLS = PHOTO.parent / "controls/Spire-Light-Controls-K1.patch"
CONTROLS_SHA = "05ef73284b7555ea4e04c5b7167845d0ccaf05538e39cfb06065812f32ec0e14"
SPEECH = ROOT / "experimental" / "speech" / "Spire-Light-Speech-K1.patch"
SPEECH_SHA = "a86e2888e13ee739dcb3fd858e554242ba7b2068340b1ec1225149bb881f12e4"
ENGINE = "0.26.1"
COMMIT = "5a13aa7ed31306242c46bd0d2c51ba545148d944"
PATCH_SHA = "8c93e1a88d87ac7e63b5dba6a4c8b67fba409bc9e0c7c9eebcf22a1df4fbc959"
# Same feature set as KJK's non-DLSS player (xtask/src/dist.rs).
FEATURES = ["--no-default-features", "--features", "wasm-mods,combat-action,combat-rtwp,fsr,relay"]
FILES = ("kjk.exe", "LICENSE.txt", "NOTICE.txt", "THIRD-PARTY-LICENSES.html", "SPIRE-ENGINE.json")
PACKS = {
    "spire-light-full": "dist/0.2.0/Spire-Light-Full-0.2.0.zip",
    "spire-light-dantooine-haze": "dist/0.4.0/Spire-Light-Dantooine-Haze-0.4.0.zip",
}


def require(condition, message):
    if not condition:
        raise ValueError(message)


def sha(path):
    with path.open("rb") as src:
        return hashlib.file_digest(src, "sha256").hexdigest()


def checkout(source):
    subprocess.run(["git", "clone", "--no-checkout", "--depth", "1", "--single-branch",
                    "--branch", f"v{ENGINE}", "https://github.com/kjk-engine/kjk.git", source],
                   check=True)
    revision = subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=source, text=True).strip()
    require(revision == COMMIT, "Unexpected KJK revision")
    subprocess.run(["git", "checkout", "--detach", COMMIT], cwd=source, check=True)
    patch = MODELS / "Spire-Light-Engine-K1-0.7.0.patch"
    require(hashlib.sha256(patch.read_bytes().replace(b"\r\n", b"\n")).hexdigest() == PATCH_SHA,
            "Unexpected Spire Light patch")
    subprocess.run([sys.executable, "-B", MODELS / "prepare.py", source, "--mode", "all", "--apply"],
                   check=True)
    apply_portraits(source)
    apply_detail(source)
    apply_checked(source, EDGES, EDGES_SHA, "edges")


def checkout_combined(source, *, clips=False, transitions=False, grip=False):
    require(not (transitions and grip), "Select only one trial after dev.17")
    checkout(source)
    apply_checked(source, PHOTO, PHOTO_SHA, "photo mode")
    apply_checked(source, CONTROLS, CONTROLS_SHA, "camera controls")
    apply_checked(source, SPEECH, SPEECH_SHA, "speech and eyelids")
    apply_checked(source, GUARD, GUARD_SHA, "layer guard")
    apply_checked(source, PROGRESS, PROGRESS_SHA, "import progress")
    apply_checked(source, VOICE_CACHE, VOICE_CACHE_SHA, "voice timing and cache check")
    apply_checked(source, EQUIPMENT, EQUIPMENT_SHA, "equipment list selection")
    apply_checked(source, LABELS, LABELS_SHA, "equipment label sizing")
    apply_checked(source, CONTAINER, CONTAINER_SHA, "local container open sound")
    apply_checked(source, SWAP, SWAP_SHA, "swap availability")
    apply_checked(source, PAIR, PAIR_SHA, "equipment caption wrapping")
    apply_checked(source, TAP, TAP_SHA, "combat switch key and help")
    apply_checked(source, ARROWS, ARROWS_SHA, "combat mode labels between arrows")
    apply_checked(source, STOCK_HEADS, STOCK_HEADS_SHA, "stock head selection")
    apply_checked(source, STOCK_PEOPLE, STOCK_PEOPLE_SHA, "stock people selection")
    apply_checked(source, STOCK_GEAR, STOCK_GEAR_SHA, "stock gear selection")
    if clips or transitions or grip:
        apply_checked(source, CLIP_CATALOG, CLIP_SHA, "Classic clip catalog")
    if transitions:
        apply_checked(source, TRANSITIONS, TRANSITIONS_SHA, "K1 gait transitions")
    if grip:
        apply_checked(source, GRIP, GRIP_SHA, "K1 rifle support")


def apply_portraits(source):
    apply_checked(source, PORTRAITS, PORTRAIT_SHA, "portrait")


def apply_detail(source):
    apply_checked(source, DETAIL, DETAIL_SHA, "detail")


def apply_checked(source, file, expected, label):
    raw = file.read_bytes().replace(b"\r\n", b"\n")
    require(hashlib.sha256(raw).hexdigest() == expected, f"Unexpected {label} patch")
    for args in (["--check"], [], ["--reverse", "--check"]):
        subprocess.run(["git", "apply", "--whitespace=error-all", *args, "-"],
                       cwd=source, input=raw, check=True)


def compile_player(source, stage):
    # The pinned rust-toolchain.toml belongs to the verified checkout.
    subprocess.run(["rustup", "toolchain", "install"], cwd=source, check=True)
    version = subprocess.check_output(["rustc", "-vV"], cwd=source, text=True)
    require("host: x86_64-pc-windows-msvc" in version and "release: 1.98.1" in version,
            "Expected Rust 1.98.1 for x86_64-pc-windows-msvc")
    licences = stage / "THIRD-PARTY-LICENSES.html"
    subprocess.run(["cargo", "about", "generate", "--locked", "--fail", "-c", "about.toml",
                    "-m", "crates/launcher/Cargo.toml", *FEATURES, "about.hbs", "-o", licences],
                   cwd=source, check=True)
    require("crates.io/crates/" in licences.read_text(encoding="utf-8"), "Empty dependency notices")
    flags = [f"--remap-path-prefix={Path.home()}=~", f"--remap-path-prefix={source}=."]
    if shutil.which("lld-link"):
        flags.append("-Clinker=lld-link")
    env = dict(os.environ, CARGO_ENCODED_RUSTFLAGS="\x1f".join(flags))
    target = source / "target"
    subprocess.run(["cargo", "build", "--locked", "--profile", "dist", "-p", "launcher",
                    "--bin", "kjk", "--target-dir", target, *FEATURES],
                   cwd=source, env=env, check=True)
    shutil.copyfile(target / "dist" / "kjk.exe", stage / "kjk.exe")
    for name in ("LICENSE", "NOTICE"):
        shutil.copyfile(source / name, stage / (name + ".txt"))


def check_exe(path):
    with path.open("rb") as src:
        dos = src.read(64)
        require(len(dos) == 64 and dos[:2] == b"MZ", "Missing Windows executable header")
        src.seek(struct.unpack_from("<I", dos, 60)[0])
        pe = src.read(26)
    require(len(pe) == 26 and pe[:6] == b"PE\0\0\x64\x86" and pe[24:] == b"\x0b\x02",
            "Expected a 64-bit Windows x86 executable")


def pack(stage, archive, *, combined=False, clips=False, transitions=False, grip=False):
    require(not (transitions and grip), "Select only one trial after dev.17")
    require(not (clips or transitions or grip) or combined, "Clip catalog requires the combined player")
    exe = stage / "kjk.exe"
    check_exe(exe)
    manifest = dict(engine=ENGINE, spire=SPIRE, commit=COMMIT, sha256=sha(exe),
                    patch_sha256=PATCH_SHA, portraits_sha256=PORTRAIT_SHA, detail_sha256=DETAIL_SHA,
                    edges_sha256=EDGES_SHA)
    if combined:
        require(SPIRE == "1.3.0-dev.1" and "checks" not in FEATURES[-1].split(","),
                "Refusing to label a test build as a combined player")
        manifest.update(spire=COMBINED, photo_sha256=PHOTO_SHA, controls_sha256=CONTROLS_SHA,
                        speech_sha256=SPEECH_SHA, guard_sha256=GUARD_SHA,
                        progress_sha256=PROGRESS_SHA, voice_cache_sha256=VOICE_CACHE_SHA,
                        equipment_sha256=EQUIPMENT_SHA, labels_sha256=LABELS_SHA,
                        container_sha256=CONTAINER_SHA,
                        swap_sha256=SWAP_SHA,
                        pair_sha256=PAIR_SHA,
                        tap_sha256=TAP_SHA,
                        arrows_sha256=ARROWS_SHA,
                        stock_heads_sha256=STOCK_HEADS_SHA,
                        stock_people_sha256=STOCK_PEOPLE_SHA,
                        stock_gear_sha256=STOCK_GEAR_SHA)
        if clips or transitions or grip:
            manifest.update(spire=CLIP_VERSION, clip_catalog_sha256=CLIP_SHA)
        if transitions:
            manifest.update(spire=TRANSITIONS_VERSION, transitions_sha256=TRANSITIONS_SHA)
        if grip:
            manifest.update(spire=GRIP_VERSION, grip_sha256=GRIP_SHA)
    (stage / FILES[-1]).write_bytes((json.dumps(manifest, indent=2) + "\n").encode())
    with zipfile.ZipFile(archive, "x", compression=zipfile.ZIP_DEFLATED) as out:
        for name in FILES:
            path = stage / name
            require(not path.is_symlink() and path.is_file() and path.stat().st_size,
                    "Invalid payload member " + name)
            item = zipfile.ZipInfo(name, (2026, 12, 30, 0, 0, 0))
            item.compress_type = zipfile.ZIP_DEFLATED
            item.create_system = 3
            item.external_attr = (0o100755 if name == "kjk.exe" else 0o100644) << 16
            with path.open("rb") as src, out.open(item, "w") as dst:
                shutil.copyfileobj(src, dst, length=1 << 20)
    with zipfile.ZipFile(archive) as check:
        require(tuple(check.namelist()) == FILES and check.testzip() is None, "Invalid engine ZIP")


def smoke(stage, work):
    """Run only the freshly compiled KJK, with a disposable profile and no game."""
    home = work / "profile"
    source = home / "mods" / "inputs"
    source.mkdir(parents=True)
    env = {k: v for k, v in os.environ.items() if not k.upper().startswith("KJK_")}
    env.update(KJK_HOME=str(home), KJK_STORE=str(work / "cache"),
               KJK_SETTINGS=str(home / "settings.json"), KJK_SAVES=str(home / "saves"))

    def run(*args):
        return subprocess.check_output([stage / "kjk.exe", *args], cwd=stage, env=env,
                                       timeout=120, encoding="utf-8")

    version = run("--version")
    print(version.strip())
    require(COMMIT in version and f"v{ENGINE}" in version, "Incorrect version stamp")
    for key, path in PACKS.items():
        dest = source / Path(path).name
        shutil.copyfile(ROOT / path, dest)
        result = json.loads(run("mod", "add", dest, "--game", "k1", "--json"))
        require(result.get("ok") and result.get("status") != "pending", f"KJK could not add {key}")
    listing = json.loads(run("mod", "list", "--game", "k1", "--json"))
    active = {r["name"] for r in listing["mods"] if r["enabled"] and not r.get("paused")}
    require(listing.get("ok") and listing.get("game") == "k1" and PACKS.keys() <= active,
            "Both graphics packs must be active in the temporary K1 profile")
    print("KJK smoke test passed", sorted(active))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--out", type=Path, required=True, help="Destination ZIP")
    variant = parser.add_mutually_exclusive_group()
    variant.add_argument("--clip-catalog", action="store_true", help="Build experimental dev.17 instead of dev.16")
    variant.add_argument("--transitions", action="store_true", help="Build dev.18 with the dev.17 clip catalog and optional K1 gait transitions")
    variant.add_argument("--grip", action="store_true", help="Build dev.19 with dev.17 and K1 rifle grip diagnostics")
    args = parser.parse_args()
    out = args.out.absolute()
    require(sys.platform == "win32", "Build on Windows x64 with MSVC")
    require(out.suffix.lower() == ".zip", "Expected an output ZIP")
    out.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(prefix="sl-") as temp:
        work = Path(temp).resolve()
        source, stage = work / "src", work / "payload"
        stage.mkdir()
        options = dict(clips=args.clip_catalog, transitions=args.transitions, grip=args.grip)
        checkout_combined(source, **options)
        compile_player(source, stage)
        smoke(stage, work)
        archive = work / "player.zip"
        pack(stage, archive, combined=True, **options)
        checksum = sha(archive)
        shutil.copyfile(archive, out)
        require(sha(out) == checksum, "Engine archive differs after copy")
        line = f"{checksum}  {out.name}\n"
        out.with_suffix(".zip.sha256").write_bytes(line.encode())
        print(line, end="")


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, subprocess.SubprocessError) as error:
        sys.exit(f"Engine build stopped. {error}")
