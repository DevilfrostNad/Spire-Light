"""Private validation build for transparent layer comparisons."""
import importlib.util
from pathlib import Path
import sys
import tempfile

ROOT = Path(__file__).resolve().parents[2]
PATCH = Path(__file__).with_name("Spire-Light-Blend-K1.patch")
PATCH_SHA = "f30d12b14e5c7333fa314b12d6e390c40a01beb5d45f2a8abf55fe3ad631f38a"


def rules():
    spec = importlib.util.spec_from_file_location("blend_engine", ROOT / "installer/engine/build.py")
    build = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(build)
    build.SPIRE += "-blend." + PATCH_SHA[:12]
    return build


def main():
    build = rules()
    build.require(sys.platform == "win32", "Build the blend player on Windows x64")
    out = ROOT / "artifacts/Spire-Light-Blend-Test.zip"
    out.parent.mkdir(exist_ok=True)
    build.require(not out.exists(), "Use a fresh build directory")
    with tempfile.TemporaryDirectory(prefix="sl-blend-") as directory:
        work = Path(directory).resolve()
        source, stage = work / "src", work / "payload"
        stage.mkdir()
        build.checkout(source)
        build.apply_checked(source, PATCH, PATCH_SHA, "blend")
        build.compile_player(source, stage)
        build.smoke(stage, work)
        build.pack(stage, out)
    checksum = f"{build.sha(out)}  {out.name}\n"
    out.with_suffix(".zip.sha256").write_bytes(checksum.encode("ascii"))
    print(checksum, end="")


if __name__ == "__main__":
    main()
