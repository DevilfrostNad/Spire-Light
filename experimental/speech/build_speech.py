"""Private validation build for speech and eyelids on K1 base heads."""
import importlib.util
from pathlib import Path
import sys
import tempfile

ROOT = Path(__file__).resolve().parents[2]
PATCH = Path(__file__).with_name("Spire-Light-Speech-K1.patch")
PATCH_SHA = "a86e2888e13ee739dcb3fd858e554242ba7b2068340b1ec1225149bb881f12e4"
HERO = PATCH.parent / "player" / "Hero-Lids-K1.patch"
HERO_SHA = "cec0d8d612bd64185aee52734ec243b88005c69326d68fd6e259d5e141806c26"


def rules():
    spec = importlib.util.spec_from_file_location("speech_engine", ROOT / "installer/engine/build.py")
    build = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(build)
    build.SPIRE += "-speech." + PATCH_SHA[:12] + ".lids." + HERO_SHA[:12]
    return build


def main():
    build = rules()
    build.require(sys.platform == "win32", "Build the speech player on Windows x64")
    out = ROOT / "artifacts/Spire-Light-Speech-Test.zip"
    out.parent.mkdir(exist_ok=True)
    build.require(not out.exists(), "Use a fresh build directory")
    with tempfile.TemporaryDirectory(prefix="sl-speech-") as directory:
        work = Path(directory).resolve()
        source, stage = work / "src", work / "payload"
        stage.mkdir()
        build.checkout(source)
        build.apply_checked(source, PATCH, PATCH_SHA, "speech")
        build.apply_checked(source, HERO, HERO_SHA, "PFHC01 eyelids")
        build.compile_player(source, stage)
        build.smoke(stage, work)
        build.pack(stage, out)
    checksum = f"{build.sha(out)}  {out.name}\n"
    out.with_suffix(".zip.sha256").write_bytes(checksum.encode("ascii"))
    print(checksum, end="")


if __name__ == "__main__":
    main()
