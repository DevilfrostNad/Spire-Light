"""Build the opt-in photo player outside normal packaging and installation."""
import importlib.util
from pathlib import Path
import sys
import tempfile

ROOT = Path(__file__).resolve().parents[2]
PATCH = Path(__file__).with_name("Spire-Light-Photo-K1.patch")
PATCH_SHA = "ef894ad0ee0dec38ee1cb4c42a12104a1845d7e5c5f7d2da13a9ebe674077d23"
KEYS = PATCH.parent / "controls/Spire-Light-Controls-K1.patch"
KEYS_SHA = "669b81af2c8252a250373c1d2188fabc856e9c4f98bd45150398b06b66cf5c95"


def rules():
    spec = importlib.util.spec_from_file_location("photo_engine", ROOT / "installer/engine/build.py")
    build = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(build)
    build.SPIRE += "-photo." + PATCH_SHA[:12] + ".keys." + KEYS_SHA[:12]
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
        build.apply_checked(source, KEYS, KEYS_SHA, "camera controls")
        build.compile_player(source, stage)
        build.smoke(stage, work)
        build.pack(stage, out)
    checksum = f"{build.sha(out)}  {out.name}\n"
    out.with_suffix(".zip.sha256").write_bytes(checksum.encode("ascii"))
    print(checksum, end="")


if __name__ == "__main__":
    main()
