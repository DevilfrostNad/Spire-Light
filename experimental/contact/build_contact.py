"""Private validation build for ankle and sole diagnostics."""
import importlib.util
from pathlib import Path
import sys
import tempfile

ROOT = Path(__file__).resolve().parents[2]
PATCH = Path(__file__).with_name("Spire-Light-Contact-K1.patch")
PATCH_SHA = "bdb301dfc611594a1502a5acad94273b69c67a1c85e563e4b5c44d132519985d"
DROID = Path(__file__).with_name("Spire-Light-Droid-K1.patch")
DROID_SHA = "fac457a97e60ed5bafd118c8890c1614778f04f25cb35cf30a858b320b44d62d"
SUPPORT = Path(__file__).with_name("Spire-Light-Support-K1.patch")
SUPPORT_SHA = "765ab18b89306783442b9fec830747f1d6a6939323c0551c0eb6c7d7dabb9afa"
BOOTS = Path(__file__).with_name("Spire-Light-Boot-K1.patch")
BOOTS_SHA = "21e4dea4444fdf6f55f5e055d6c7fa7fd10404da77ed278e8374bcbcbfd8827c"
STEP = Path(__file__).with_name("Spire-Light-Backstep-K1.patch")
STEP_SHA = "e439a278014203d661e8fb8a57fbdccba4fec0bfb12a4ed2890e253b06861345"
FAR = Path(__file__).with_name("Spire-Light-FarPoses-K1.patch")
FAR_SHA = "a528e5f22abd71e1a42344c8cdf3638a9eaae57a44b0089f571e98f21333972c"


def rules(*, support=False, far=False, boots=False, step=False):
    spec = importlib.util.spec_from_file_location("contact_engine", ROOT / "installer/engine/build.py")
    build = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(build)
    build.SPIRE += "-contact." + PATCH_SHA[:12] + ".droid." + DROID_SHA[:12]
    if support:
        build.SPIRE += ".support." + SUPPORT_SHA[:12]
    if far:
        build.require(support, "Use far poses only after the support patch")
        build.SPIRE += ".far." + FAR_SHA[:12]
    if boots:
        build.require(far, "Use boot measurements after the far poses patch")
        build.SPIRE += ".boots." + BOOTS_SHA[:12]
    if step:
        build.require(boots, "Measure the boot surface before testing backsteps")
        build.SPIRE += ".step." + STEP_SHA[:12]
    return build


def main():
    build = rules(support=True, far=True, boots=True, step=True)
    build.require(sys.platform == "win32", "Build the contact player on Windows x64")
    out = ROOT / "artifacts/Spire-Light-Contact-Test.zip"
    out.parent.mkdir(exist_ok=True)
    build.require(not out.exists(), "Use a fresh build directory")
    with tempfile.TemporaryDirectory(prefix="sl-contact-") as directory:
        work = Path(directory).resolve()
        source, stage = work / "src", work / "payload"
        stage.mkdir()
        build.checkout(source)
        build.apply_checked(source, PATCH, PATCH_SHA, "contact")
        build.apply_checked(source, DROID, DROID_SHA, "droid contact")
        build.apply_checked(source, SUPPORT, SUPPORT_SHA, "visible floor and droid stance trial")
        build.apply_checked(source, FAR, FAR_SHA, "off-screen posing trial")
        build.apply_checked(source, BOOTS, BOOTS_SHA, "skinned boot clearance")
        build.apply_checked(source, STEP, STEP_SHA, "experimental backstep clearance")
        build.compile_player(source, stage)
        build.smoke(stage, work)
        build.pack(stage, out)
    checksum = f"{build.sha(out)}  {out.name}\n"
    out.with_suffix(".zip.sha256").write_bytes(checksum.encode("ascii"))
    print(checksum, end="")


if __name__ == "__main__":
    main()
