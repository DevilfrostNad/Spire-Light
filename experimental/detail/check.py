"""Run the actual patched geometry pass on synthetic data."""
import argparse
import base64
import gzip
import runpy
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile

HERE = Path(__file__).resolve().parent


def viewer(parts, metal):
    """Share the 0.7 renderer and its controls with the new geometry samples."""
    page = (HERE.parent / "models/viewer.html").read_text(encoding="utf-8")
    tabs, widgets = (HERE / "lab.html").read_text(encoding="utf-8").split("<!-- toolbar -->")
    caption, metrics = widgets.split("<!-- report -->")
    style, tabs = tabs.split("</style>")
    script = (HERE / "lab.js").read_text(encoding="utf-8")
    assert [part["id"] for part in metal] == ["armor", "weapons", "droids"]
    data = json.dumps({"parts": parts, "metal": metal}, separators=(",", ":"), allow_nan=False).encode()
    for anchor, replacement in (
        ("Эндар Спайр · 3D", "1.5 Preview 1 · 3D"),
        ("Эндар Спайр · Геометрия персонажа", "1.5 · Геометрия моделей"),
        ("<h1>Геометрия персонажа</h1>", "<h1>Геометрия моделей</h1>"),
        ("Авторская учебная модель вне игры.", "Учебные образцы без ресурсов игры."),
        ("<strong>До</strong>", "<strong>Исходная</strong>"),
        ("<strong>После</strong>", "<strong>Детализация</strong>"),
        ("</head>", style + "</style>\n</head>"),
        ('<div class="toolbar">', tabs + '<div class="toolbar">' + caption),
        ("<noscript>", metrics + "<noscript>"),
        ("async function load(){", script + "\nasync function load(){"),
        ("const {parts}=await", "const {parts,metal}=await"),
        ("report(parts);controls();draw();", "report(parts);controls();subjects(metal);draw();"),
        ("__MODEL__", base64.b64encode(gzip.compress(data, mtime=0)).decode("ascii")),
    ):
        assert page.count(anchor) == 1, anchor
        page = page.replace(anchor, replacement)
    (HERE / "Spire-Light-Detail.html").write_bytes(page.encode())


def configurations(stock_heads=False, stock_people=False, stock_gear=False):
    # The low four bits are geometry groups. Bits 4 and 5 ask for an
    # origin check on the head and body. Bit 6 is the universal modifier.
    stock_people = stock_people or stock_gear
    keys = ("people", "armor", "weapons", "droids")
    groups = [(",".join(key for i, key in enumerate(keys) if mask & (1 << i)) or "off", mask)
              for mask in range(16)]
    values = groups.copy()
    values.extend((value, 0) for value in (None, "", "on", "People", "armor,people,armor",
                                          "armor,off", "weapons,unknown", "droids,"))
    if stock_heads or stock_people:
        values.extend((value.replace("people", "people-stock-heads"), mask | 16)
                      for value, mask in groups if mask & 1)
        values.extend((value, 0) for value in ("people,people-stock-heads", "people-stock-heads,people",
                                              "people-stock-heads,people-stock-heads",
                                              "people-stock-heads,bad"))
    if stock_people:
        values.extend((value.replace("people", "people-stock-only"), mask | 16 | 32)
                      for value, mask in groups if mask & 1)
        values.extend([("armor,people-stock-only,droids,weapons", 15 | 16 | 32),
                       ("droids,people-stock-heads", 9 | 16)])
        # All three spellings refer to the same group. Reject the entire
        # list on a duplicate, even if other groups separate the two.
        values.extend((value, 0) for value in (
            "people,people", "people-stock-only,people-stock-only",
            "people,people-stock-only", "people-stock-only,people",
            "people-stock-heads,people-stock-only", "people-stock-only,people-stock-heads",
            "people-stock-only,bad", "armor,people-stock-only,weapons,people-stock-heads,droids",
            "people-stock-heads,droids,people,armor,people-stock-only", "droids,people-stock-only,armor,droids",
        ))
    if stock_gear:
        values.extend((value + ",stock-only", mask | 16 | 32 | 64)
                      for value, mask in groups if mask)
        values.append(("droids,weapons,armor,people,stock-only", 127))
        values.extend((value, 0) for value in (
            "stock-only", "off,stock-only", "stock-only,people", "armor,stock-only,weapons",
            "weapons,stock-only,stock-only", "droids,droids,stock-only", "people,stock-only,",
            "armor,stock-only,unknown", "people-stock-heads,stock-only", "people-stock-only,stock-only",
            "people-stock-only,armor,weapons,droids,stock-only", "armor,people-stock-heads,stock-only",
        ))
    return values


def rust(root, demo=False, stock_heads=False, stock_people=False, stock_gear=False):
    # Reuse the existing model lab's synthetic MeshIr and SkinIr constructors.
    fixture = (HERE.parent / "models/check_models.rs").read_text(encoding="utf-8")
    program = fixture[:fixture.index("fn main()")]
    for name in ("checks.rs", "sample.rs", "metal.rs"):
        program += (HERE / name).read_text(encoding="utf-8")
    with tempfile.TemporaryDirectory(prefix="spire-detail-") as work:
        project = Path(work)
        manifest = '''[workspace]
[package]
name = "detail_check"
version = "0.1.0"
edition = "2024"
[features]
stock-heads = []
stock-people = ["stock-heads"]
stock-gear = ["stock-people"]
[dependencies]
glam = "=0.33.11"
serde_json = "=1.0.157"
'''
        for name in ("asset_odyssey", "vfs"):
            path = json.dumps((root / "crates" / name).as_posix())
            manifest += f"{name} = {{ path = {path} }}\n"
        (project / "Cargo.toml").write_text(manifest, encoding="utf-8")
        shutil.copyfile(root / "Cargo.lock", project / "Cargo.lock")
        src = project / "src"
        src.mkdir()
        (src / "main.rs").write_text("#![allow(dead_code, unused_imports)]\n" + program, encoding="utf-8")
        if stock_gear:
            # Exercise the actual wardrobe and post-arm gates, including the
            # resolver lookups. checks.rs supplies a tiny in-memory scene.
            scene = (root / "crates/game/src/viewer.rs").read_text(encoding="utf-8")
            start = scene.index("pub(crate) use spire_models::stock_weapons_only;")
            end = scene.index("/// What `Viewer::place_appearance`", start)
            gate = scene[start:end].replace("bevy::log::info!", "let _ = format!")
            (src / "gear.rs").write_text(gate, encoding="utf-8")
        # Test-only assertion at the commit point of each pass. Check both
        # sides of every split edge and the exact inserted skin/UV records.
        rust = (root / "crates/game/src/viewer/spire_models.rs").read_text(encoding="utf-8")
        anchor = "    *mesh = result;"
        assert rust.count(anchor) == 1
        rust = rust.replace(anchor, """    let mut offset = 0.0;
    verify_edges(mesh, &result, &mut offset);
    assert!(offset <= cap + 1e-6);
""" + anchor)
        rust += (HERE.parent / "models/verify_edges.rs").read_text(encoding="utf-8")
        (src / "spire_models.rs").write_text(rust, encoding="utf-8")
        env = os.environ.copy()
        env.setdefault("CARGO_TARGET_DIR", str(project / "target"))
        env.setdefault("CARGO_PROFILE_DEV_DEBUG", "0")

        values = configurations(stock_heads, stock_people, stock_gear)
        cargo = ["cargo", "run", "--offline", "--quiet", "--manifest-path", str(project / "Cargo.toml")]
        if stock_gear:
            cargo.extend(["--features", "stock-gear"])
            env["KJK_SPIRE_MODELS"] = "off"
        elif stock_heads or stock_people:
            cargo.extend(["--features", "stock-people" if stock_people else "stock-heads"])
        for value, expected in values:
            env.pop("KJK_SPIRE_DETAIL", None)
            if value is not None:
                env["KJK_SPIRE_DETAIL"] = value
            subprocess.run([*cargo, "--", str(expected)], cwd=root, env=env, check=True)
        models = HERE.parent / "models"
        source = runpy.run_path(str(models / "bust.py"))["parts"]
        env["KJK_SPIRE_DETAIL"] = "people"
        raw = subprocess.check_output([*cargo, "--", "sample"], cwd=root,
                                     input=json.dumps({"parts": source}).encode(), env=env)
        parts = json.loads(raw)["parts"]
        totals = [sum(len(p.get(field, p)["indices"]) for p in parts) // 3
                  for field in ("before", "after")]
        print("Synthetic triangles, original and detail", totals)
        env["KJK_SPIRE_DETAIL"] = "armor,weapons,droids"
        result = subprocess.check_output([*cargo, "--", "metal"], cwd=root, env=env)
        metal = json.loads(result)["parts"]
        for part in metal:
            print(part["id"], "triangles", len(part["indices"]) // 3, "->",
                  len(part["after"]["indices"]) // 3, "radial error (mm)",
                  part["error_before_mm"], "->", part["error_after_mm"])
        if demo:
            viewer(parts, metal)
    print(f"Rust geometry checks passed for {len(values)} configurations")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("source", type=Path, help="Patched KJK checkout")
    parser.add_argument("--demo", action="store_true", help="Build the offline synthetic viewer")
    parser.add_argument("--stock-heads", action="store_true", help="Check dev.14 head origins and combinations")
    parser.add_argument("--stock-people", action="store_true", help="Check dev.15 head and body origins and combinations")
    parser.add_argument("--stock-gear", action="store_true", help="Check dev.16 stock-only and all earlier detail modes")
    args = parser.parse_args()
    rust(args.source.resolve(), args.demo, args.stock_heads, args.stock_people, args.stock_gear)
