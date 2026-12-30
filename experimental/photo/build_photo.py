"""Build the opt-in photo player outside normal packaging and installation."""
import importlib.util
from pathlib import Path
import sys
import tempfile

ROOT = Path(__file__).resolve().parents[2]
PATCH = Path(__file__).with_name("Spire-Light-Photo-K1.patch")
PATCH_SHA = "3ef1395849fa083339a9fc9087d38c93563ce76521655c0a952c57c1a39b556f"


def rules():
    spec = importlib.util.spec_from_file_location("photo_engine", ROOT / "installer/engine/build.py")
    build = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(build)
    build.SPIRE += "-photo." + PATCH_SHA[:12]
    return build


def main():
    build = rules()
    build.require(sys.platform == "win32", "Build the photo player on Windows x64")
    out = ROOT / "artifacts/Spire-Light-Photo-Test.zip"
    out.parent.mkdir(exist_ok=True)
    build.require(not out.exists(), "Use a fresh build directory")
    with tempfile.TemporaryDirectory(prefix="sl-photo-") as directory:
        work = Path(directory).resolve()
        source, stage = work / "src", work / "payload"
        stage.mkdir()
        build.checkout(source)
        build.apply_checked(source, PATCH, PATCH_SHA, "photo mode")
        build.compile_player(source, stage)
        build.smoke(stage, work)
        build.pack(stage, out)
    checksum = f"{build.sha(out)}  {out.name}\n"
    out.with_suffix(".zip.sha256").write_bytes(checksum.encode("ascii"))
    print(checksum, end="")


if __name__ == "__main__":
    main()
