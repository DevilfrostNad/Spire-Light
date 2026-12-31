"""Compile an isolated, non-distribution player with KJK's campaign commands."""
from __future__ import annotations

import importlib.util
import os
from pathlib import Path
import subprocess
import sys
import tempfile

ROOT = Path(__file__).resolve().parents[2]
TRACE = Path(__file__).with_name("Spire-Light-Trace-K1.patch")
TRACE_SHA = "b1322e2519d81aaf82bb0c0692b5579b3856dd9781d702af038256822eebecd9"
NEXT = Path(__file__).with_name("Spire-Light-Next-K1.patch")
NEXT_SHA = "c3d538cf7a698f01891fee646fb61d4756e059f809bcf264bdeddf3c6e73e874"
ROUND = Path(__file__).with_name("Spire-Light-Round-K1.patch")
ROUND_SHA = "ff9a70b2ee433e9f40dc8ce0d2fe4a6f4f8bcf9c33171aadb3bec6d1e8c9561c"
STEER = Path(__file__).with_name("Spire-Light-Steer-K1.patch")
STEER_SHA = "1471e4b8c43127407677e11a13c1283bdf921b06e1d212196d67bcf05f5e65f0"
APPROACH = Path(__file__).with_name("Spire-Light-Approach-K1.patch")
APPROACH_SHA = "2869fb3046ff5add01eff13ea436d13e02e528f32b6c26a1da6512fa265c0415"


def rules(*, trace=False, next_candidate=False, rounds=False, steer=False, approach=False):
    steer = steer or approach
    rounds = rounds or steer
    next_candidate = next_candidate or rounds
    # Keep the extra feature and incompatible version marker private to this
    # module instance. Normal player packaging must never accept a QA build.
    spec = importlib.util.spec_from_file_location("campaign_build", ROOT / "installer/engine/build.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    module.SPIRE += "-campaign-qa"
    if trace or next_candidate:
        module.SPIRE += ".trace." + TRACE_SHA[:12]
    if next_candidate:
        module.SPIRE += ".next." + NEXT_SHA[:12]
    if rounds:
        module.SPIRE += ".round." + ROUND_SHA[:12]
    if steer:
        module.SPIRE += ".steer." + STEER_SHA[:12]
    if approach:
        module.SPIRE += ".approach." + APPROACH_SHA[:12]
    flags, features = module.FEATURES[:-1], module.FEATURES[-1]
    module.require(flags == ["--no-default-features", "--features"] and "checks" not in features.split(","),
                   "Review the player feature list before building the campaign tool")
    module.FEATURES = [*flags, features + ",checks"]
    return module


def main():
    build = rules(approach=True)
    build.require(sys.platform == "win32", "Build the QA tool on Windows x64")
    out = ROOT / "artifacts" / "Spire-Light-Campaign-QA.zip"
    out.parent.mkdir(exist_ok=True)
    build.require(not out.exists(), "Use a clean output folder for a new build")
    with tempfile.TemporaryDirectory(prefix="sl-qa-") as directory:
        work = Path(directory).resolve()
        source, stage = work / "src", work / "payload"
        stage.mkdir()
        build.checkout(source)
        build.apply_checked(source, TRACE, TRACE_SHA, "campaign diagnostics")
        build.apply_checked(source, NEXT, NEXT_SHA, "K1 next candidate experiment")
        build.apply_checked(source, ROUND, ROUND_SHA, "classic combat observations")
        build.apply_checked(source, STEER, STEER_SHA, "classic pursuit observations")
        build.apply_checked(source, APPROACH, APPROACH_SHA, "classic pursuit candidate")
        build.compile_player(source, stage)
        build.smoke(stage, work)
        env = {k: v for k, v in os.environ.items() if not k.upper().startswith("KJK_")}
        env.update(KJK_HOME=str(work / "profile"), KJK_STORE=str(work / "cache"),
                   KJK_SETTINGS=str(work / "profile/settings.json"), KJK_SAVES=str(work / "profile/saves"))
        for verb in ("chain", "playthrough"):
            subprocess.run([stage / "kjk.exe", verb, "--help"], cwd=stage, env=env, timeout=60,
                           check=True, stdout=subprocess.DEVNULL)
        build.pack(stage, out)
    checksum = f"{build.sha(out)}  {out.name}\n"
    out.with_suffix(".zip.sha256").write_bytes(checksum.encode("ascii"))
    print(checksum, end="")


if __name__ == "__main__":
    main()
