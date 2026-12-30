"""Render K1 chain saves on a trusted installed player with two Spire Light packs."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tomllib

from check_loads import DETAIL, MODES, SLOTS, check, local, script
from run_chain import ROOT, require


def prepare(install, chain, out, expected, ja=None):
    app = install / "App"
    info = json.loads(local(app, "install.json"))
    player = app / "Engine/kjk.exe"
    require(not player.is_symlink() and player.resolve().is_relative_to(app)
            and info["PlayerSHA"].lower() == expected.lower() ==
            hashlib.sha256(local(app, "Engine/kjk.exe", 512 << 20)).hexdigest(),
            "Use the expected installed player.")
    game, tsl = [Path(info[k]).resolve(strict=True) for k in ("K1", "K2")]
    require(all((g / "chitin.key").is_file() for g in (game, tsl)), "Check both KOTOR installs.")
    profile = install / "User/profiles/spire-session.toml"
    profile_data = tomllib.loads(local(install, "User/profiles/spire-session.toml").decode("utf-8-sig"))
    enabled = [layer for layer in profile_data["layers"] if layer.get("enabled", True)]
    require(profile_data["game"] == "k1" and [layer["kind"] for layer in enabled] ==
            ["install", "mod_folder", "mod_folder"], "Expected K1 with only Full and Haze.")
    for name, layer in zip(("spire-light-full", "spire-light-dantooine-haze"), enabled[1:]):
        require(layer["name"] == name and (profile.parent / layer["path"]).resolve(strict=True) ==
                app / "Mods" / name, "Expected the installed Spire Light packs.")
    settings = json.loads(local(install, "User/settings.json"))
    ja = (ja or Path(settings["install.ja"])).resolve(strict=True)
    require((ja / "GameData/base/assets0.pk3").is_file(), "Check Jedi Academy.")
    require(not any(out.is_relative_to(folder) for folder in (ROOT, install, chain, game, tsl, ja))
            and out.parent.is_dir() and not out.exists(), "Use a fresh output directory.")
    summary = json.loads(local(chain, "summary.json"))
    require(summary.get("hybrid") is False and summary.get("routes_met") == 29 and
            summary.get("slots") == 19, "Use a completed base chain.")
    out.mkdir()
    return player, game, tsl, ja, profile, settings


def capture(paths, saves, root, slot, mode, *, size="1280x720", display=None, guard=False):
    player, game, tsl, ja, profile, settings = paths
    require(slot in SLOTS and mode in MODES, "Unexpected test case.")
    require(size in ("1280x720", "1920x1080") and all(k.startswith("display.") for k in display or {}),
            "Unsupported display settings.")
    root.mkdir()
    for folder in ("home", "store", "saves/" + slot):
        (root / folder).mkdir(parents=True)
    for name in ("save.kjkv", "meta.json", "story.json", "screen.png"):
        if name in ("save.kjkv", "meta.json") or (saves / slot / name).exists():
            (root / "saves" / slot / name).write_bytes(local(saves, slot + "/" + name))
    env = {k: v for k, v in os.environ.items() if not k.upper().startswith("KJK_")}
    env.update(KJK_KOTOR1=str(game), KJK_KOTOR2=str(tsl), KJK_HOME=str(root / "home"),
               KJK_SETTINGS=str(root / "settings.json"), KJK_STORE=str(root / "store"),
               KJK_SAVES=str(root / "saves"), KJK_SPIRE_DETAIL=DETAIL, KJK_SPIRE_MODELS="off",
               KJK_SPIRE_GRASS="full", KJK_SPIRE_PORTRAITS="on", KJK_LEGACY_BLEND_MERGE="0",
               KJK_MOVIES="0", KJK_MUTE="1", KJK_UNCAPPED="1", KJK_NO_SPLASH="1", RUST_LOG="info")
    cfg = {**settings, **(display or {}), "display.size": size, "display.mode": "window", "display.vsync": "false",
           "display.frame_limit": "0", "game.autosave": "false", "feedback.tutorials": "false",
           "game.combat_mode": MODES[mode][0] or "ja",
           "game.saber_rules": "ja" if mode == "ja" else "advanced"}
    if guard:
        file = "odyssey_ambient.wesl"
        shader = local(ROOT, "installer/shading/" + file)
        require(hashlib.sha256(shader.replace(b"\r\n", b"\n")).hexdigest() ==
                "b0f533c49639d9dbf201e3fc16018342ef5fb13e438292ebc86f80e5a687d3ce",
                "Review the ambient shader before comparison.")
        folder = root / "shader"
        folder.mkdir()
        (folder / file).write_bytes(shader)
        env["KJK_SHADER_DIR"] = str(folder)
    if mode == "ja":
        env["KJK_JA"] = cfg["install.ja"] = str(ja)
    (root / "settings.json").write_text(json.dumps(cfg), encoding="utf-8")
    args = ["--profile", str(profile), "--load", slot, "--headless", "--size", size,
            "--cmds", script(slot, tone=display is not None)]
    run = dict(args=args, detail=DETAIL, mode=mode, portraits="on")
    (root / "run.json").write_text(json.dumps(run), encoding="utf-8")
    with (root / "console.txt").open("xb") as log:
        subprocess.run([player, *args], env=env, cwd=root, stdin=subprocess.DEVNULL, stdout=log,
                       stderr=subprocess.STDOUT, timeout=300, check=True)
    logs = list((root / "home/logs").glob("*/kjk.log"))
    require(len(logs) == 1, "Expected a single game run.")
    parent = logs[0].parent
    for name in ("manifest.json", "loaded.json", "settled.json", "scene.png"):
        (root / name).write_bytes(local(root, str((parent / name).relative_to(root))))
    lines = local(root, str(logs[0].relative_to(root))).decode("utf-8-sig").splitlines()
    keep = {re.sub("^.*?: (Spire Light )", r"\1", line) for line in lines if re.search(
        r"Spire Light (detail|portrait)|runs on stand-ins|left out|starts without|\bERROR\b", line)}
    (root / "evidence.txt").write_text("\n".join(sorted(keep)) + "\n", encoding="utf-8")
    return check(root, saves, slot, mode, size, tone=display is not None)


def tone_cases():
    base = {"display.preset": "custom", "display.tonemap": "agx", "display.bloom": "1.00",
            "display.dark_room_light": "0.35", "display.exposure_bias": "0.0",
            "display.msaa": "taa", "display.pbr": "true", "display.lighting": "enhanced"}
    changes = {"base": {"display.dark_room_light": "0.00"}, "lamp": {},
               "ev": {"display.exposure_bias": "0.3"}, "aces": {"display.tonemap": "aces"},
               "nobloom": {"display.bloom": "0.00"}, "lamprepeat": {}, "guard": {}}
    for size in ("1280x720", "1920x1080"):
        for name, options in changes.items():
            yield f"stage-tone{name}{size.split('x')[1]}-classic-03", size, {**base, **options}


def main():
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    for flag in ("install", "chain", "out"):
        parser.add_argument("--" + flag, type=Path, required=True)
    parser.add_argument("--ja", type=Path, help="Jedi Academy root when not in settings")
    parser.add_argument("--sha256", required=True, help="trusted SHA-256 of installed kjk.exe")
    parser.add_argument("--tone", action="store_true", help="compare the Undercity lighting instead")
    args = parser.parse_args()
    require(not args.out.is_symlink(), "Use a new folder.")
    out, chain = args.out.resolve(), args.chain.resolve()
    paths = prepare(args.install.resolve(), chain, out, args.sha256, args.ja)
    if args.tone:
        for name, size, display in tone_cases():
            row = capture(paths, chain / "saves", out / name, "k1-03", "classic",
                          size=size, display=display, guard=name.startswith("stage-toneguard"))
            print(json.dumps(dict(row, variant=name)), flush=True)
        return
    for slot in sorted(SLOTS):
        for mode in MODES:
            root = out / f"stage-base-{mode}-{slot[-2:]}"
            print(json.dumps(capture(paths, chain / "saves", root, slot, mode)), flush=True)


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, KeyError, TypeError, subprocess.SubprocessError) as exc:
        sys.exit(f"Campaign render stopped. {exc}")
