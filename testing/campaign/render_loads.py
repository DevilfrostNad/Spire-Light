"""Render K1 chain saves on a trusted installed player with verified Spire Light layers."""
import argparse
from contextlib import nullcontext
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile
import tomllib

from check_loads import DETAIL, MODES, SLOTS, WarmingUp, check, local, script
from run_chain import ROOT, require


AMBIENT = "odyssey_ambient.wesl"
SHADERS = {
    AMBIENT: "4e15e22577d258d7f80cc0b10de04bca5d8717ebaedf8f7dd5c79d62d4af36a8",
    "odyssey_lightmap.wesl": "9e49aa16fcb049a8141b29c99b805f5abc3d54e9954d8c7706c4b8d2dcd4a45d",
    "odyssey_water.wesl": "fb7a40aae5b047bfe404bae43eb9b53c79c149d464278d23fcf4b835af10f4ab",
    "legacy_blend.wesl": "9026d70bc775e394de9dcad36137abc41e5ec9749128862902bd08b5a38d7a7c",
}
GUARDED = {"display.preset": "custom", "display.msaa": "taa", "display.effects": "high",
           "display.lighting": "enhanced", "display.pbr": "true", "display.water": "enhanced",
           "display.dark_room_light": "0.35", "display.frame_gen": "off",
           "display.rt_direct": "off", "display.rt_reflections": "false", "display.rt_gi": "false"}


def shader_sources(guarded):
    sources = {}
    for name in (SHADERS if guarded else [AMBIENT]):
        data = local(ROOT, "installer/shading/" + name).replace(b"\r\n", b"\n")
        require(hashlib.sha256(data).hexdigest() == SHADERS[name],
                f"Review {name} before the campaign run.")
        sources[name] = data
    return sources


def verify_shaders(root, lines, guarded):
    folder = root / "shader"
    sources = shader_sources(guarded)
    require(not folder.is_symlink() and folder.resolve(strict=True) == folder
            and {f.name for f in folder.iterdir()} == set(sources)
            and all(local(folder, name) == data for name, data in sources.items()),
            "Unexpected shader files.")
    paths = [line.split("KJK_SHADER_DIR:", 1)[1] for line in lines if "KJK_SHADER_DIR:" in line]
    require(paths == [f" the shaders it holds are read from {folder}"], "Wrong shader directory.")
    native = any(line.endswith("INFO game_render::legacy_blend: Spire Light layer guard active")
                 for line in lines)
    require(native == guarded, "Unexpected transparency guard state.")
    require(not any("failed to process shader" in line.lower() or " ERROR " in line for line in lines),
            "Review shader errors.")
    if guarded:
        cfg = json.loads(local(root, "settings.json"))
        require(all(cfg.get(k) == v for k, v in GUARDED.items()), "Wrong guarded settings.")


SOUNDS = "sl-container-sounds"


def profile_path(install, container_sounds):
    profile = install / "User/profiles/spire-session.toml"
    profile_data = tomllib.loads(local(install, "User/profiles/spire-session.toml").decode("utf-8-sig"))
    enabled = [layer for layer in profile_data["layers"] if layer.get("enabled", True)]
    packs = ["spire-light-full", "spire-light-dantooine-haze"]
    if container_sounds:
        packs.append(SOUNDS)
    require(profile_data["game"] == "k1" and [layer["kind"] for layer in enabled] ==
            ["install"] + ["mod_folder"] * len(packs), "Unexpected active K1 layers.")
    for name, layer in zip(packs, enabled[1:]):
        folder = install / ("User/Addons" if name == SOUNDS else "App/Mods") / name
        require(layer["name"] == name and (profile.parent / layer["path"]).resolve(strict=True) ==
                folder, "Expected the installed Spire Light packs.")
        if name == SOUNDS:
            records = folder / "records"
            require({f.name for f in folder.iterdir()} == {"mod.toml", "records"} and
                    records.resolve(strict=True) == records and not records.is_symlink() and
                    {f.name for f in records.iterdir()} == {"containers.rec.toml"},
                    "Unexpected files in the sound pack.")
            for file in ("mod.toml", "records/containers.rec.toml"):
                require(local(folder, file) == local(ROOT / "installer/mods/containers", file),
                        "Container sound pack differs from the launcher sources.")
    return profile


def verify_mod_count(lines, container_sounds):
    counts = {line.rsplit("The profile has ", 1)[1] for line in lines if "The profile has " in line}
    require(counts == {"3 mods." if container_sounds else "2 mods."}, "Check the active mod count.")


def prepare(install, chain, out, expected, ja=None, *, container_sounds=False):
    app = install / "App"
    info = json.loads(local(app, "install.json"))
    player = app / "Engine/kjk.exe"
    require(not player.is_symlink() and player.resolve().is_relative_to(app)
            and info["PlayerSHA"].lower() == expected.lower() ==
            hashlib.sha256(local(app, "Engine/kjk.exe", 512 << 20)).hexdigest(),
            "Use the expected installed player.")
    game, tsl = [Path(info[k]).resolve(strict=True) for k in ("K1", "K2")]
    require(all((g / "chitin.key").is_file() for g in (game, tsl)), "Check both KOTOR installs.")
    profile = profile_path(install, container_sounds)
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


def capture(paths, saves, root, slot, mode, *, size="1280x720", display=None, room_only=False,
            guarded=False, container_sounds=False, cache=None):
    player, game, tsl, ja, profile, settings = paths
    require(slot in SLOTS and mode in MODES, "Unexpected test case.")
    require(size in ("1280x720", "1920x1080") and all(k.startswith("display.") for k in display or {}),
            "Unsupported display settings.")
    require(not guarded or (display is None and not room_only), "Use one campaign test at a time.")
    root.mkdir()
    for folder in ("home", "saves/" + slot):
        (root / folder).mkdir(parents=True)
    store = root / "store" if cache is None else cache / mode
    store.mkdir(exist_ok=cache is not None)
    require(not store.is_symlink() and store.resolve(strict=True) == store.absolute(),
            "Use a local KJK cache without links.")
    for name in ("save.kjkv", "meta.json", "story.json", "screen.png"):
        if name in ("save.kjkv", "meta.json") or (saves / slot / name).exists():
            (root / "saves" / slot / name).write_bytes(local(saves, slot + "/" + name))
    env = {k: v for k, v in os.environ.items() if not k.upper().startswith("KJK_")}
    env.update(KJK_KOTOR1=str(game), KJK_KOTOR2=str(tsl), KJK_HOME=str(root / "home"),
               KJK_SETTINGS=str(root / "settings.json"), KJK_STORE=str(store),
               KJK_SAVES=str(root / "saves"), KJK_SPIRE_DETAIL=DETAIL, KJK_SPIRE_MODELS="off",
               KJK_SPIRE_GRASS="full", KJK_SPIRE_PORTRAITS="on", KJK_LEGACY_BLEND_MERGE="0",
               KJK_MOVIES="0", KJK_MUTE="1", KJK_UNCAPPED="1", KJK_NO_SPLASH="1", RUST_LOG="info")
    cfg = {**settings, **(display or {}), "display.size": size, "display.mode": "window", "display.vsync": "false",
           "display.frame_limit": "0", "game.autosave": "false", "feedback.tutorials": "false",
           "game.combat_mode": MODES[mode][0] or "ja",
           "game.saber_rules": "ja" if mode == "ja" else "advanced"}
    if room_only or guarded:
        folder = root / "shader"
        folder.mkdir()
        for name, body in shader_sources(guarded).items():
            (folder / name).write_bytes(body)
        env["KJK_SHADER_DIR"] = str(folder)
    if guarded:
        cfg.update(GUARDED)
        env["KJK_SPIRE_LAYER_GUARD"] = "on"
    if mode == "ja":
        env["KJK_JA"] = cfg["install.ja"] = str(ja)
    (root / "settings.json").write_text(json.dumps(cfg), encoding="utf-8")
    args = ["--profile", str(profile), "--load", slot, "--headless", "--size", size,
            "--cmds", script(slot, tone=display is not None)]
    run = dict(args=args, detail=DETAIL, mode=mode, portraits="on")
    if cache is not None:
        run["shared_cache"] = True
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
    verify_mod_count(lines, container_sounds)
    if room_only or guarded:
        verify_shaders(root, lines, guarded)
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
    parser.add_argument("--container-sounds", action="store_true", help="require the bundled K1 sound pack")
    variant = parser.add_mutually_exclusive_group()
    variant.add_argument("--guarded", action="store_true", help="use TAA and four checked shaders")
    variant.add_argument("--tone", action="store_true", help="compare the Undercity lighting instead")
    parser.add_argument("--retry-warmup", action="store_true", help="repeat a slot once if shaders are still compiling")
    parser.add_argument("--shared-cache", action="store_true",
                        help="reuse a temporary store per combat mode for this batch only")
    args = parser.parse_args()
    require(not (args.tone and args.retry_warmup), "Use a fresh tone series for lighting comparisons.")
    require(not args.out.is_symlink(), "Use a new folder.")
    out, chain = args.out.resolve(), args.chain.resolve()
    if args.tone or args.guarded:
        shader_sources(args.guarded)
    paths = prepare(args.install.resolve(), chain, out, args.sha256, args.ja, container_sounds=args.container_sounds)
    # Only the fresh batch owns these stores. Captures, settings and saves
    # never enter the temporary directory, including on a failed warm-up.
    with (tempfile.TemporaryDirectory(dir=out, prefix="kjk-cache-")
          if args.shared_cache else nullcontext()) as temp:
        render_series(paths, chain, out, args, Path(temp) if temp else None)


def render_series(paths, chain, out, args, cache):
    options = dict(guarded=args.guarded, container_sounds=args.container_sounds)
    if args.tone:
        for name, size, display in tone_cases():
            row = capture(paths, chain / "saves", out / name, "k1-03", "classic", cache=cache,
                          size=size, display=display, room_only=name.startswith("stage-toneguard"), **options)
            print(json.dumps(dict(row, variant=name, **options)), flush=True)
        return
    for slot in sorted(SLOTS):
        for mode in MODES:
            root = out / f"stage-base-{mode}-{slot[-2:]}"
            try:
                row = capture(paths, chain / "saves", root, slot, mode, cache=cache, **options)
            except WarmingUp as exc:
                if not args.retry_warmup:
                    raise
                print(f"{root.name}: {exc}. Retrying once.", file=sys.stderr, flush=True)
                row = capture(paths, chain / "saves", out / ("retry-" + root.name),
                              slot, mode, cache=cache, **options)
                row["retried"] = True
            print(json.dumps(dict(row, **options)), flush=True)


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, KeyError, TypeError, subprocess.SubprocessError) as exc:
        sys.exit(f"Campaign render stopped. {exc}")
